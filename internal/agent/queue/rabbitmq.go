package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	botJobsExchange    = "bot.jobs.exchange"
	botNodeQueuePrefix = "bot.jobs.node."
)

// NodeRouter 负责将 botID 解析到具体的工作节点 ID。
type NodeRouter interface {
	NodeID() string
	ResolveNode(ctx context.Context, botID int64) (string, error)
}

// RabbitMQ 负责按节点专属队列投递任务，本地 Queue 继续保证同 Bot 串行与取消执行。
type RabbitMQ struct {
	conn      *amqp.Connection
	publisher *amqp.Channel
	consumer  *amqp.Channel
	router    NodeRouter
	queueName string

	pubMu    sync.Mutex // amqp.Channel 非并发安全，发布与确认需加锁保护
	mu       sync.RWMutex
	executor *Queue
}

// NewRabbitMQ 初始化 MQ 连接并声明当前节点专属的任务队列（routingKey = router.NodeID()）。
func NewRabbitMQ(url string, router NodeRouter) (_ *RabbitMQ, err error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("连接 RabbitMQ: %w", err)
	}
	defer func() {
		if err != nil {
			if closeErr := conn.Close(); closeErr != nil {
				slog.Warn("初始化失败后关闭 RabbitMQ 连接失败", "err", closeErr)
			}
		}
	}()

	publisher, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("创建发布频道: %w", err)
	}
	consumer, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("创建消费频道: %w", err)
	}

	nodeID := router.NodeID()
	queueName := botNodeQueuePrefix + nodeID

	if err = publisher.ExchangeDeclare(botJobsExchange, "direct", true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("声明任务交换机: %w", err)
	}
	if _, err = publisher.QueueDeclare(queueName, true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("声明节点任务队列 %q: %w", queueName, err)
	}
	if err = publisher.QueueBind(queueName, nodeID, botJobsExchange, false, nil); err != nil {
		return nil, fmt.Errorf("绑定节点任务队列 %q: %w", queueName, err)
	}
	if err = publisher.Confirm(false); err != nil {
		return nil, fmt.Errorf("开启发布确认: %w", err)
	}

	return &RabbitMQ{
		conn:      conn,
		publisher: publisher,
		consumer:  consumer,
		router:    router,
		queueName: queueName,
	}, nil
}

// Push 先通过 NodeRouter 确定 bot 归属的目标节点，再以目标节点 ID 作为 routingKey 投递到其专属队列。
func (q *RabbitMQ) Push(ctx context.Context, job Job) error {
	targetNode, err := q.router.ResolveNode(ctx, job.BotID)
	if err != nil {
		return fmt.Errorf("解析任务目标节点失败: %w", err)
	}

	body, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("序列化任务: %w", err)
	}

	q.pubMu.Lock()
	defer q.pubMu.Unlock()

	confirm, err := q.publisher.PublishWithDeferredConfirmWithContext(
		ctx,
		botJobsExchange,
		targetNode,
		false,
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         body,
		},
	)
	if err != nil {
		return fmt.Errorf("发布任务: %w", err)
	}
	acked, err := confirm.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("等待发布确认: %w", err)
	}
	if !acked {
		return errors.New("RabbitMQ 拒绝了任务消息")
	}
	slog.Debug("RabbitMQ 已确认任务发布", "botID", job.BotID, "userID", job.UserID, "source", job.Source, "targetNode", targetNode)
	return nil
}

// Run 消费本节点专属队列中的任务，交由本地 Queue 按 bot 串行调度执行，并在空闲时回调 onIdle 休眠容器。
func (q *RabbitMQ) Run(ctx context.Context, concurrency int, idleTimeout time.Duration, run func(context.Context, Job), onIdle func(botID int64)) error {
	executor := New(concurrency, idleTimeout, func(ctx context.Context, job Job) {
		defer func() {
			if job.done != nil {
				job.done()
			}
		}()
		run(ctx, job)
	}, onIdle)

	q.mu.Lock()
	q.executor = executor
	q.mu.Unlock()

	if err := q.consumer.Qos(concurrency, 0, false); err != nil {
		return fmt.Errorf("设置消费并发数: %w", err)
	}
	consumerTag := "bot-worker-" + q.router.NodeID()
	deliveries, err := q.consumer.Consume(q.queueName, consumerTag, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("启动任务消费者: %w", err)
	}
	slog.Info("RabbitMQ 节点任务消费者启动", "queue", q.queueName, "concurrency", concurrency, "idleTimeout", idleTimeout)

	for {
		select {
		case <-ctx.Done():
			slog.Info("RabbitMQ 任务消费者停止", "err", ctx.Err())
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("RabbitMQ 消费频道已关闭")
			}
			dispatch(executor, delivery)
		}
	}
}

// dispatch 把 Broker 的 ACK 绑定到任务真正执行完成，而不是收到消息就确认。
func dispatch(executor *Queue, delivery amqp.Delivery) {
	var job Job
	if err := json.Unmarshal(delivery.Body, &job); err != nil {
		slog.Warn("丢弃无法解析的任务", "deliveryTag", delivery.DeliveryTag, "err", err)
		if nackErr := delivery.Nack(false, false); nackErr != nil {
			slog.Error("拒绝无法解析的任务失败", "deliveryTag", delivery.DeliveryTag, "err", nackErr)
		}
		return
	}

	job.done = func() {
		if err := delivery.Ack(false); err != nil {
			slog.Error("确认任务消息失败", "botID", job.BotID, "deliveryTag", delivery.DeliveryTag, "err", err)
		}
	}
	if err := executor.Push(job); err != nil {
		slog.Debug("任务执行队列已满，准备重新入队", "botID", job.BotID, "deliveryTag", delivery.DeliveryTag, "err", err)
		if nackErr := delivery.Nack(false, true); nackErr != nil {
			slog.Error("任务重新入队失败", "botID", job.BotID, "deliveryTag", delivery.DeliveryTag, "err", nackErr)
		}
	}
}

func (q *RabbitMQ) Cancel(botID int64) {
	q.mu.RLock()
	executor := q.executor
	q.mu.RUnlock()
	if executor != nil {
		executor.Cancel(botID)
	} else {
		slog.Debug("任务消费者尚未启动，跳过取消请求", "botID", botID)
	}
}

func (q *RabbitMQ) Close() error {
	return q.conn.Close()
}
