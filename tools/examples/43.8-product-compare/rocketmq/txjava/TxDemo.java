// 43.8 生产版（RocketMQ 官方 Java 客户端 5.3.1）：半消息 + 回查的完整闭环
// 这个例子的用处是关掉一个坑：Go 客户端 apache/rocketmq-client-go v2.1.2 的
// 事务生产者收不到 broker 的回查请求（broker 日志：Check transaction failed,
// channel table is empty），所以回查这一段只能用官方 Java 客户端验证。
//
// 在本机跑（jar 从 apache/rocketmq:5.3.1 镜像里拷出来，见 README）：
//   javac -cp ".cache/rmq-lib/*" -d rocketmq/txjava rocketmq/txjava/TxDemo.java
//   java -Xmx512m -cp ".cache/rmq-lib/*:rocketmq/txjava" TxDemo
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

    public static void main(String[] args) throws Exception {
        DefaultMQPushConsumer c = new DefaultMQPushConsumer("tx-java-consumer-438");
        c.setNamesrvAddr("127.0.0.1:9876");
        c.subscribe("tx-java-438", "*");
        c.registerMessageListener((MessageListenerConcurrently) (msgs, ctx) -> {
            for (MessageExt m : msgs) {
                System.out.printf("%6.2fs  [Java 消费] %s%n",
                        (System.currentTimeMillis() - T0) / 1000.0, new String(m.getBody()));
            }
            return ConsumeConcurrentlyStatus.CONSUME_SUCCESS;
        });
        c.start();
        System.out.printf("%6.2fs  消费者已启动（组 tx-java-consumer-438）%n",
                (System.currentTimeMillis() - T0) / 1000.0);

        TransactionMQProducer p = new TransactionMQProducer("tx-java-producer-438");
        p.setNamesrvAddr("127.0.0.1:9876");
        p.setTransactionListener(new TransactionListener() {
            @Override
            public LocalTransactionState executeLocalTransaction(Message msg, Object arg) {
                String k = msg.getUserProperty("case");
                if ("unknown".equals(k)) {
                    System.out.printf("%6.2fs  [本地事务] %s：提交成功，但不给 broker 回话%n",
                            (System.currentTimeMillis() - T0) / 1000.0, k);
                    return LocalTransactionState.UNKNOW;
                }
                if ("rollback".equals(k)) {
                    System.out.printf("%6.2fs  [本地事务] %s：库存不足 → 回滚半消息%n",
                            (System.currentTimeMillis() - T0) / 1000.0, k);
                    return LocalTransactionState.ROLLBACK_MESSAGE;
                }
                System.out.printf("%6.2fs  [本地事务] %s：扣款成功 → 提交半消息%n",
                        (System.currentTimeMillis() - T0) / 1000.0, k);
                return LocalTransactionState.COMMIT_MESSAGE;
            }

            @Override
            public LocalTransactionState checkLocalTransaction(MessageExt msg) {
                System.out.printf("%6.2fs  [回查] broker 问：%s 到底成没成？→ 查库：成了 → 提交%n",
                        (System.currentTimeMillis() - T0) / 1000.0, msg.getUserProperty("case"));
                return LocalTransactionState.COMMIT_MESSAGE;
            }
        });
        p.start();

        for (String k : new String[]{"commit", "rollback", "unknown"}) {
            Message m = new Message("tx-java-438", ("tx-" + k).getBytes());
            m.putUserProperty("case", k);
            p.sendMessageInTransaction(m, null);
            System.out.printf("%6.2fs  [发送] 半消息 tx-%s 已发出%n",
                    (System.currentTimeMillis() - T0) / 1000.0, k);
            Thread.sleep(500);
        }
        System.out.printf("%6.2fs  等待回查（broker 的 transactionCheckInterval 已改成 5 秒）……%n",
                (System.currentTimeMillis() - T0) / 1000.0);
        Thread.sleep(40_000);
        c.shutdown();
        p.shutdown();
    }
}
