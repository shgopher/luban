// RocketMQ 5.3.1 的顺序队列对照实验。
//
// 为什么用 Java：RocketMQ 的顺序语义靠客户端的 MessageQueueSelector 和
// MessageListenerOrderly 两个类表达，这两个类只存在于官方 Java 客户端；
// 官方镜像自带 javac 与 rocketmq-client-5.3.1.jar，编译运行不需要联网。
//
// 三个子命令：
//   produce   选定一条队列发送 N 条带序号的消息（orderId 决定选哪条队列）
//   orderly   顺序监听器消费，打印到达顺序
//   concurrent 并发监听器消费，打印到达顺序
//
// 运行环境变量 NAMESRV_ADDR（默认 rmqnamesrv:9876）。
import java.util.ArrayList;
import java.util.List;

import org.apache.rocketmq.client.consumer.DefaultMQPushConsumer;
import org.apache.rocketmq.client.consumer.listener.ConsumeConcurrentlyStatus;
import org.apache.rocketmq.client.consumer.listener.ConsumeOrderlyStatus;
import org.apache.rocketmq.client.consumer.listener.MessageListenerConcurrently;
import org.apache.rocketmq.client.consumer.listener.MessageListenerOrderly;
import org.apache.rocketmq.client.producer.DefaultMQProducer;
import org.apache.rocketmq.client.producer.MessageQueueSelector;
import org.apache.rocketmq.client.producer.SendResult;
import org.apache.rocketmq.common.consumer.ConsumeFromWhere;
import org.apache.rocketmq.common.message.Message;
import org.apache.rocketmq.common.message.MessageExt;
import org.apache.rocketmq.common.message.MessageQueue;

public class OrderDemo {
    static final String NS = System.getenv().getOrDefault("NAMESRV_ADDR", "rmqnamesrv:9876");

    public static void main(String[] args) throws Exception {
        String mode = args[0];
        String topic = args[1];
        String orderId = args[2];
        int n = Integer.parseInt(args[3]);
        int start = args.length > 4 ? Integer.parseInt(args[4]) : 1;
        switch (mode) {
            case "produce":
                produce(topic, orderId, n, start);
                break;
            case "orderly":
                consume(topic, orderId, n, true);
                break;
            case "concurrent":
                consume(topic, orderId, n, false);
                break;
            default:
                System.err.println("unknown mode " + mode);
                System.exit(2);
        }
    }

    // 选队列：同一个 orderId 算出的下标相同，于是它的消息永远进同一条队列。
    static void produce(String topic, String orderId, int n, int start) throws Exception {
        DefaultMQProducer p = new DefaultMQProducer("pg-order-" + orderId);
        p.setNamesrvAddr(NS);
        p.start();
        for (int i = start; i < start + n; i++) {
            Message m = new Message(topic, "order:" + orderId, ("order=" + orderId + " seq=" + i).getBytes());
            m.setKeys(orderId);
            SendResult r = p.send(m, new MessageQueueSelector() {
                public MessageQueue select(List<MessageQueue> mqs, Message msg, Object arg) {
                    int idx = Math.abs(arg.toString().hashCode()) % mqs.size();
                    return mqs.get(idx);
                }
            }, orderId);
            System.out.printf("send seq=%d -> queueId=%d offset=%d queueCount=%d%n",
                    i, r.getMessageQueue().getQueueId(), r.getQueueOffset(), p.fetchPublishMessageQueues(topic).size());
        }
        p.shutdown();
    }

    static void consume(String topic, String orderId, int expect, boolean orderly) throws Exception {
        String group = (orderly ? "g-orderly-" : "g-conc-") + orderId + "-" + System.currentTimeMillis();
        DefaultMQPushConsumer c = new DefaultMQPushConsumer(group);
        c.setNamesrvAddr(NS);
        c.setConsumeFromWhere(ConsumeFromWhere.CONSUME_FROM_FIRST_OFFSET);
        c.setConsumeMessageBatchMaxSize(1);
        c.subscribe(topic, "*");

        List<Integer> arrival = new ArrayList<>();
        final long[] deadline = {System.currentTimeMillis() + 40_000};

        if (orderly) {
            c.registerMessageListener((MessageListenerOrderly) (msgs, ctx) -> {
                for (MessageExt m : msgs) {
                    record(arrival, m, expect, orderly);
                }
                return ConsumeOrderlyStatus.SUCCESS;
            });
        } else {
            c.registerMessageListener((MessageListenerConcurrently) (msgs, ctx) -> {
                for (MessageExt m : msgs) {
                    record(arrival, m, expect, orderly);
                }
                return ConsumeConcurrentlyStatus.CONSUME_SUCCESS;
            });
        }
        c.start();
        while (arrival.size() < expect && System.currentTimeMillis() < deadline[0]) {
            Thread.sleep(100);
        }
        c.shutdown();
        report(arrival, orderly);
    }

    static synchronized void record(List<Integer> arrival, MessageExt m, int expect, boolean orderly) {
        String body = new String(m.getBody());
        int seq = Integer.parseInt(body.split("seq=")[1].trim());
        arrival.add(seq);
        try {
            Thread.sleep(5); // 假装在处理业务
        } catch (InterruptedException ignored) {
        }
        if (arrival.size() == expect) {
            report(arrival, orderly);
            System.exit(0);
        }
    }

    static void report(List<Integer> arrival, boolean orderly) {
        int inv = 0;
        for (int i = 0; i < arrival.size(); i++) {
            for (int j = i + 1; j < arrival.size(); j++) {
                if (arrival.get(i) > arrival.get(j)) {
                    inv++;
                }
            }
        }
        List<Integer> show = arrival.subList(0, Math.min(12, arrival.size()));
        System.out.printf("%s 消费 %d 条，前 12 个到达序号 %s，逆序对 %d%n",
                orderly ? "顺序监听器" : "并发监听器", arrival.size(), show, inv);
    }
}
