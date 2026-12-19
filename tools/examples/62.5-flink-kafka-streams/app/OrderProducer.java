import org.apache.kafka.clients.producer.KafkaProducer;
import org.apache.kafka.clients.producer.ProducerConfig;
import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.common.serialization.StringSerializer;

import java.time.Instant;
import java.util.Properties;

// 给 Kafka Streams 演示造数据：
//   12 条订单，每条显式带事件时间戳（都在 10:00:00–10:00:11），key=地区；
//   3 条“下一分钟的 0 元订单”（时间 10:01:05，key 分别是 north/south/west），
//   它们把各自分区（task）的流时间推过 10:01:00，10:00 这一分钟的窗口才会关。
// 用法：java -cp ... OrderProducer luban625-kafka:9092 [all|no-tick|close-only]
public class OrderProducer {
    public static void main(String[] args) throws Exception {
        String bootstrap = args.length > 0 ? args[0] : "luban625-kafka:9092";
        String mode = args.length > 1 ? args[1] : "all";
        boolean withOrders = !mode.equals("close-only");
        boolean withClose = !mode.equals("no-tick");

        String[][] rows = {
                {"north", "10"}, {"south", "11"}, {"west", "12"},
                {"north", "13"}, {"south", "14"}, {"west", "15"},
                {"north", "16"}, {"south", "17"}, {"west", "18"},
                {"north", "19"}, {"south", "20"}, {"west", "21"},
        };

        Properties p = new Properties();
        p.put(ProducerConfig.BOOTSTRAP_SERVERS_CONFIG, bootstrap);
        p.put(ProducerConfig.KEY_SERIALIZER_CLASS_CONFIG, StringSerializer.class.getName());
        p.put(ProducerConfig.VALUE_SERIALIZER_CLASS_CONFIG, StringSerializer.class.getName());
        p.put(ProducerConfig.ACKS_CONFIG, "all");

        long base = Instant.parse("2026-12-17T02:00:00Z").toEpochMilli(); // = 10:00:00 +08:00
        try (KafkaProducer<String, String> producer = new KafkaProducer<>(p)) {
            int n = 0;
            if (withOrders) {
                for (int r = 0; r < 4; r++) {       // 4 轮，每轮 north/south/west 各一条
                    for (int j = 0; j < 3; j++) {
                        String[] row = rows[r * 3 + j];
                        long ts = base + (r * 3 + j) * 1000L;   // 10:00:00, 10:00:01, ...
                        producer.send(new ProducerRecord<>(
                                "orders-streams", null, ts, row[0], row[0] + "," + row[1]));
                        n++;
                    }
                }
            }
            if (withClose) {
                String[] regions = {"north", "south", "west"};
                for (String region : regions) {
                    // 同一 key 会落到同一分区/同一个 task；时间 10:01:05 越过窗口右边界 10:01:00
                    producer.send(new ProducerRecord<>(
                            "orders-streams", null, base + 65000L, region, region + ",0"));
                    n++;
                }
            }
            producer.flush();
            System.out.println("produced " + n + " records to orders-streams");
        }
    }
}