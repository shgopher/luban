// 43.8 生产版（RocketMQ 官方 Java 客户端 5.3.1）：半消息 + 回查的完整闭环
// 这个例子的用处是关掉一个坑：Go 客户端 apache/rocketmq-client-go v2.1.2 的
// 事务生产者收不到 broker 的回查请求（broker 日志：Check transaction failed,
// channel table is empty），所以回查这一段只能用官方 Java 客户端验证。
//
// 编译与运行都在 broker 容器里做（镜像是 apache/rocketmq:5.3.1，自带 javac 与 lib/*.jar）：
//   docker cp TxDemo.java rmq437-broker:/tmp/tx/
//   docker exec rmq437-broker sh -c 'cd /tmp/tx && javac -cp "/home/rocketmq/rocketmq-5.3.1/lib/*" -d . TxDemo.java'
//   docker exec rmq437-broker sh -c 'cd /tmp/tx && java -cp "/home/rocketmq/rocketmq-5.3.1/lib/*:." TxDemo'
import org.apache.rocketmq.client.consumer.DefaultMQPushConsumer;
import org.apache.rocketmq.client.consumer.listener.ConsumeConcurrentlyStatus;
import org.apache.rocketmq.client.consumer.listener.MessageListenerConcurrently;
import org.apache.rocketmq.client.producer.LocalTransactionState;
import org.apache.rocketmq.client.producer.TransactionListener;
import org.apache.rocketmq.client.producer.TransactionMQProducer;
import org.apache.rocketmq.common.message.Message;
import org.apache.rocketmq.common.message.MessageExt;

public class TxDemo {
    static final long T0 = System.currentTimeMillis();

    static void log(String fmt, Object... args) {
        System.out.printf("%6.2fs  " + fmt + "%n",
                (System.currentTimeMillis() - T0) / 1000.0, args);
    }

    public static void main(String[] args) throws Exception {
        DefaultMQPushConsumer c = new DefaultMQPushConsumer("tx-java-consumer-438");
        c.setNamesrvAddr("127.0.0.1:9876");
        c.subscribe("tx-java-438", "*");
        c.registerMessageListener((MessageListenerConcurrently) (msgs, ctx) -> {
            for (MessageExt m : msgs) {
                log("[Java 消费] %s", new String(m.getBody()));
            }
            return ConsumeConcurrentlyStatus.CONSUME_SUCCESS;
        });
        c.start();
        log("消费者已启动（组 tx-java-consumer-438）");

        TransactionMQProducer p = new TransactionMQProducer("tx-java-producer-438");
        p.setNamesrvAddr("127.0.0.1:9876");
        p.setTransactionListener(new TransactionListener() {
            @Override
            public LocalTransactionState executeLocalTransaction(Message msg, Object arg) {
                String k = msg.getKeys();
                if ("unknown".equals(k)) {
                    log("[本地事务] %s：提交成功，但不给 broker 回话", k);
                    return LocalTransactionState.UNKNOW;
                }
                if ("rollback".equals(k)) {
                    log("[本地事务] %s：库存不足 → 回滚半消息", k);
                    return LocalTransactionState.ROLLBACK_MESSAGE;
                }
                log("[本地事务] %s：扣款成功 → 提交半消息", k);
                return LocalTransactionState.COMMIT_MESSAGE;
            }

            @Override
            public LocalTransactionState checkLocalTransaction(MessageExt msg) {
                log("[回查] broker 问：%s 到底成没成？→ 查库：成了 → 提交", msg.getKeys());
                return LocalTransactionState.COMMIT_MESSAGE;
            }
        });
        p.start();

        for (String k : new String[]{"commit", "rollback", "unknown"}) {
            Message m = new Message("tx-java-438", ("tx-" + k).getBytes());
            m.setKeys(k);
            p.sendMessageInTransaction(m, null);
            log("[发送] 半消息 tx-%s 已发出", k);
            Thread.sleep(500);
        }
        log("等待回查（broker 的 transactionCheckInterval 已改成 5 秒）……");
        Thread.sleep(40_000);
        c.shutdown();
        p.shutdown();
    }
}
