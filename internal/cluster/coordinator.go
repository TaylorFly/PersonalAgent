// Package cluster 基于 Redis 协调多节点：节点心跳发现、bot 粘性路由与跨机取消广播。
package cluster

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	aliveKeyPrefix    = "worker:alive:" // redis中记录那些节点还活着
	botRouteKeyPrefix = "bot:node:"     // 记录bot归哪个服务器管
	cancelChannel     = "bot:cancel"
	wakeChannelPrefix = "bot:wake:" // 每个节点专属的唤醒频道

	heartbeatInterval = 5 * time.Second
	heartbeatTTL      = 15 * time.Second
)

// Coordinator 负责在 Redis 中维护节点存活状态、bot 到节点的路由映射以及跨节点停止广播。
type Coordinator struct {
	rdb    *redis.Client
	nodeID string
}

func NewCoordinator(rdb *redis.Client, nodeID string) *Coordinator {
	return &Coordinator{rdb: rdb, nodeID: nodeID}
}

func (c *Coordinator) NodeID() string {
	return c.nodeID
}

func aliveKey(nodeID string) string {
	return aliveKeyPrefix + nodeID
}

func botRouteKey(botID int64) string {
	return botRouteKeyPrefix + strconv.FormatInt(botID, 10)
}

func wakeChannel(nodeID string) string {
	return wakeChannelPrefix + nodeID
}

// StartHeartbeat 立即注册当前节点存活键，并在后台周期续约直到 ctx 取消。
func (c *Coordinator) StartHeartbeat(ctx context.Context) {
	if err := c.refreshHeartbeat(ctx); err != nil {
		slog.Error("初始节点心跳注册失败", "nodeID", c.nodeID, "err", err)
	} else {
		slog.Info("节点心跳已注册", "nodeID", c.nodeID, "ttl", heartbeatTTL)
	}

	go func() {
		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				// 优雅停机的时候清理自身节点
				cleanCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = c.rdb.Del(cleanCtx, aliveKey(c.nodeID)).Err()
				cancel()
				slog.Info("节点心跳已停止", "nodeID", c.nodeID)
				return
			case <-ticker.C:
				if err := c.refreshHeartbeat(ctx); err != nil && ctx.Err() == nil {
					slog.Warn("节点心跳续约失败", "nodeID", c.nodeID, "err", err)
				}
			}
		}
	}()
}

func (c *Coordinator) refreshHeartbeat(ctx context.Context) error {
	return c.rdb.Set(ctx, aliveKey(c.nodeID), "1", heartbeatTTL).Err()
}

// ListAliveNodes 扫描当前所有存活的节点 ID。
func (c *Coordinator) ListAliveNodes(ctx context.Context) ([]string, error) {
	var (
		cursor uint64
		nodes  []string
	)
	for {
		keys, next, err := c.rdb.Scan(ctx, cursor, aliveKeyPrefix+"*", 100).Result()
		if err != nil {
			return nil, fmt.Errorf("扫描存活节点失败: %w", err)
		}
		for _, k := range keys {
			if id := strings.TrimPrefix(k, aliveKeyPrefix); id != "" {
				nodes = append(nodes, id)
			}
		}
		cursor = next
		if cursor == 0 {
			return nodes, nil
		}
	}
}

// 并发写入当前routeKey对应的节点
// 如果只看cur，无法判断出它是已经挂掉的节点还是刚被别的并发请求换上的节点
//  1. 如果查询不到这个key,说明这是第一次写入,可以直接写入
//  2. 如果查询到了这个key,无法判断是挂掉的还是被别的并发请求换上来的,通过CAS判断
//     2.1 如果这个cur等于之前查询到的argv,说明在此之前没有人写
//     2.2 如果不等于说明被写过了,当前就应该拒绝
var casBindRouteScript = redis.NewScript(`
local cur = redis.call("GET", KEYS[1])

if cur == false or cur == ARGV[1] then
	redis.call("SET", KEYS[1], ARGV[2])
	return ARGV[2]
end
return cur
`)

// ResolveNode 查询或分配 bot_id 当前归属的节点：
//   - 若 Redis 中已有映射且该节点仍存活，直接复用（多轮高频对话粘性路由）；
//   - 若无映射或原节点已失联，则从存活节点中随机挑选一台，并通过 Lua CAS 原子写入映射。
//
// 如果查询到routeKey则直接返回，如果没有查询到，不能直接写入，原因:
//   - 如果有两台服务器一起set，那会出问题，但是如果用setnx，那以前是有的，所以只能先del，但是先del再set这两步不是原子的
//   - 为什么一定要先del? 如果不del，那另外一台服务器先setnx，然后认为写入成功了，返回node，本服务器再删除，再setnx，另外一台服务器就错了
func (c *Coordinator) ResolveNode(ctx context.Context, botID int64) (string, error) {
	routeKey := botRouteKey(botID)

	current, err := c.rdb.Get(ctx, routeKey).Result() // 找到运行该 bot 的机器，但不代表机器还活着
	staleNode := ""
	switch {
	case err == nil && current != "":
		alive, err := c.rdb.Exists(ctx, aliveKey(current)).Result()
		if err != nil {
			return "", fmt.Errorf("检查节点 %q 存活状态失败: %w", current, err)
		}
		if alive > 0 {
			return current, nil
		}
		staleNode = current
		slog.Warn("bot 原归属节点已失联，准备重新分配", "botID", botID, "staleNode", staleNode)
	case err != nil && !errors.Is(err, redis.Nil): // Key不存在返回哨兵错误 redis.Nil
		return "", fmt.Errorf("读取 bot 路由失败: %w", err)
	}

	nodes, err := c.ListAliveNodes(ctx)
	if err != nil {
		return "", err
	}
	if len(nodes) == 0 {
		return "", errors.New("没有可用的工作节点")
	}

	picked := nodes[rand.IntN(len(nodes))]

	winner, err := casBindRouteScript.Run(ctx, c.rdb, []string{routeKey}, staleNode, picked).Text()
	if err != nil {
		return "", fmt.Errorf("分配 bot 路由失败: %w", err)
	}
	if winner == picked {
		if staleNode != "" {
			slog.Info("bot 已重新分配节点", "botID", botID, "staleNode", staleNode, "nodeID", winner)
		} else {
			slog.Info("bot 已绑定节点", "botID", botID, "nodeID", winner)
		}
	}
	return winner, nil
}

var casReleaseRouteScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)

// ReleaseBot 在会话休眠并上传 OSS 后，原子释放本节点持有的 bot 路由映射。
// 仅当当前映射仍指向本节点时才删除，避免假死节点恢复后误删其他节点的新归属。
func (c *Coordinator) ReleaseBot(ctx context.Context, botID int64) error {
	routeKey := botRouteKey(botID)
	deleted, err := casReleaseRouteScript.Run(ctx, c.rdb, []string{routeKey}, c.nodeID).Int64()
	if err != nil {
		return fmt.Errorf("释放 bot 路由失败: %w", err)
	}
	if deleted > 0 {
		slog.Info("已释放 bot 路由映射", "botID", botID, "nodeID", c.nodeID)
	}
	return nil
}

// PublishWake 向目标节点的专属唤醒频道发布 botID，通知其立刻拉取数据库中的待执行任务。
func (c *Coordinator) PublishWake(ctx context.Context, nodeID string, botID int64) error {
	return c.rdb.Publish(ctx, wakeChannel(nodeID), strconv.FormatInt(botID, 10)).Err()
}

// SubscribeWake 订阅本节点的专属唤醒频道并回调 onWake。回调函数在 Dispatcher 中
// 回调的逻辑实际上就是在lane中放一个struct{}
func (c *Coordinator) SubscribeWake(ctx context.Context, onWake func(botID int64)) {
	chName := wakeChannel(c.nodeID)
	pubsub := c.rdb.Subscribe(ctx, chName)
	slog.Info("已订阅节点唤醒频道", "channel", chName, "nodeID", c.nodeID)

	go func() {
		defer pubsub.Close()
		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				botID, err := strconv.ParseInt(strings.TrimSpace(msg.Payload), 10, 64)
				if err != nil || botID <= 0 {
					slog.Warn("收到非法节点唤醒消息", "channel", chName, "payload", msg.Payload, "err", err)
					continue
				}
				onWake(botID)
			}
		}
	}()
}

// PublishCancel 向集群广播停止指令，使实际运行该 bot 的节点中断当前任务。
func (c *Coordinator) PublishCancel(ctx context.Context, botID int64) error {
	return c.rdb.Publish(ctx, cancelChannel, strconv.FormatInt(botID, 10)).Err()
}

// SubscribeCancel 监听跨节点停止广播并回调 onCancel。
func (c *Coordinator) SubscribeCancel(ctx context.Context, onCancel func(botID int64)) {
	pubsub := c.rdb.Subscribe(ctx, cancelChannel)
	slog.Info("已订阅跨节点停止广播", "channel", cancelChannel, "nodeID", c.nodeID)

	go func() {
		defer pubsub.Close()
		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				botID, err := strconv.ParseInt(strings.TrimSpace(msg.Payload), 10, 64)
				if err != nil {
					slog.Warn("收到非法停止广播消息", "payload", msg.Payload, "err", err)
					continue
				}
				onCancel(botID)
			}
		}
	}()
}
