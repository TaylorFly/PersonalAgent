package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	botJobsExchange   = "bot.jobs.exchange"
	botJobsQueue      = "bot.jobs.queue"
	botJobsRoutingKey = "bot.jobs.run"
)

// RabbitMQ 负责持久化任务，Queue 继续负责同一 Bot 串行执行和取消运行中的任务。
type RabbitMQ struct {
	conn      *amqp.Connection
	publisher *amqp.Channel
	consumer  *amqp.Channel

	mu       sync.RWMutex
	executor *Queue
}

// 创建MQ: conn/交换机/Queue
func NewRabbitMQ(url string) (_ *RabbitMQ, err error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("连接 RabbitMQ: %w", err)
	}
	defer func() {
		if err != nil {
			_ = conn.Close()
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

	if err = publisher.ExchangeDeclare(botJobsExchange, "direct", true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("声明任务交换机: %w", err)
	}
	if _, err = publisher.QueueDeclare(botJobsQueue, true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("声明任务队列: %w", err)
	}
	if err = publisher.QueueBind(botJobsQueue, botJobsRoutingKey, botJobsExchange, false, nil); err != nil {
		return nil, fmt.Errorf("绑定任务队列: %w", err)
	}
	if err = publisher.Confirm(false); err != nil {
		return nil, fmt.Errorf("开启发布确认: %w", err)
	}

	return &RabbitMQ{conn: conn, publisher: publisher, consumer: consumer}, nil
}

// Push 发布持久化消息并等待 Broker 确认；业务层仍然只负责入队。
func (q *RabbitMQ) Push(ctx context.Context, job Job) error {
	return q.publish(ctx, botJobsExchange, botJobsRoutingKey, job)
}

// PushDelayed 按延迟时长分队列，避免长 TTL 的消息挡住后面的短延迟消息。
// 消息到期后通过死信交换机进入现有任务队列，空闲的延迟队列自动清理。
func (q *RabbitMQ) PushDelayed(ctx context.Context, job Job, delay time.Duration) error {
	ttl := delay.Milliseconds()
	if ttl <= 0 {
		return errors.New("delay 必须至少为 1ms")
	}

	name := fmt.Sprintf("%s.delay.%d", botJobsQueue, ttl)
	_, err := q.publisher.QueueDeclare(name, true, false, false, false, amqp.Table{
		"x-message-ttl":             ttl,
		"x-dead-letter-exchange":    botJobsExchange,
		"x-dead-letter-routing-key": botJobsRoutingKey,
		"x-expires":                 ttl + time.Hour.Milliseconds(),
	})
	if err != nil {
		return fmt.Errorf("声明延迟队列: %w", err)
	}
	return q.publish(ctx, "", name, job)
}

func (q *RabbitMQ) publish(ctx context.Context, exchange, routingKey string, job Job) error {
	body, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("序列化任务: %w", err)
	}

	// 这里返回一条确认对象，如果RabbitMQ确认接受该消息，会ACK一下，此时confirm.wait会收到
	confirm, err := q.publisher.PublishWithDeferredConfirmWithContext(
		ctx,
		exchange,
		routingKey,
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
	// 这里会阻塞直到RabbitMQ ACK该消息
	acked, err := confirm.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("等待发布确认: %w", err)
	}
	if !acked {
		return errors.New("RabbitMQ 拒绝了任务消息")
	}
	return nil
}

// Run 消费 RabbitMQ 中的任务，再交给现有 Queue 调度和执行。
// concurrency: 全局同时跑几个bot, MQ的prefetch设置为concurrency
// run：service传来的真正执行job的方法，调用bot对应的agent处理
func (q *RabbitMQ) Run(ctx context.Context, concurrency int, run func(context.Context, Job)) error {
	// 创建一个queue,包含很多lane,可以用来调度job
	executor := New(concurrency, func(ctx context.Context, job Job) {
		defer func() {
			if job.done != nil {
				// job.done会Ack,也就是agent执行完成之后可以继续处理
				job.done()
			}
		}()
		run(ctx, job)
	})
	q.mu.Lock()
	q.executor = executor
	q.mu.Unlock()

	if err := q.consumer.Qos(concurrency, 0, false); err != nil {
		return fmt.Errorf("设置消费并发数: %w", err)
	}
	deliveries, err := q.consumer.Consume(botJobsQueue, "bot-worker", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("启动任务消费者: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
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
		log.Printf("丢弃无法解析的任务: %v", err)
		_ = delivery.Nack(false, false) // 任务无法解析，无需放回mq，直接丢弃即可
		return
	}

	job.done = func() {
		if err := delivery.Ack(false); err != nil {
			log.Printf("确认任务消息失败: %v", err)
		}
	}
	if err := executor.Push(job); err != nil {
		_ = delivery.Nack(false, true)
	}
}

func (q *RabbitMQ) Cancel(botID int64) {
	q.mu.RLock()
	executor := q.executor
	q.mu.RUnlock()
	if executor != nil {
		executor.Cancel(botID)
	}
}

func (q *RabbitMQ) Close() error {
	return q.conn.Close()
}
