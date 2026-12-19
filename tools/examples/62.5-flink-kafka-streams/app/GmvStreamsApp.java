import org.apache.kafka.common.serialization.Serdes;
import org.apache.kafka.common.utils.Bytes;
import org.apache.kafka.streams.KafkaStreams;
import org.apache.kafka.streams.KeyValue;
import org.apache.kafka.streams.StreamsBuilder;
import org.apache.kafka.streams.StreamsConfig;
import org.apache.kafka.streams.kstream.Consumed;
import org.apache.kafka.streams.kstream.Grouped;
import org.apache.kafka.streams.kstream.Materialized;
import org.apache.kafka.streams.kstream.Produced;
import org.apache.kafka.streams.kstream.Suppressed;
import org.apache.kafka.streams.kstream.TimeWindows;
import org.apache.kafka.streams.state.WindowStore;

import java.time.Duration;
import java.util.Properties;

// 62.5 生产版：Kafka Streams 3.7.0 的 1 分钟滚动窗口 GMV 聚合。
// 输入 orders-streams 的值形如 "north,10"（地区,金额），输出 gmv-streams 为 "地区" -> "窗口内合计"。
public class GmvStreamsApp {
    public static void main(String[] args) {
        String bootstrap = args.length > 0 ? args[0] : "luban625-kafka:9092";

        Properties props = new Properties();
        props.put(StreamsConfig.APPLICATION_ID_CONFIG, "gmv-streams-app");
        props.put(StreamsConfig.BOOTSTRAP_SERVERS_CONFIG, bootstrap);
        // 三条关键配置：EOS v2、尽快提交（让中间结果更快可见）、状态缓存上限
        props.put(StreamsConfig.PROCESSING_GUARANTEE_CONFIG, StreamsConfig.EXACTLY_ONCE_V2);
        props.put(StreamsConfig.COMMIT_INTERVAL_MS_CONFIG, 100);
        props.put("statestore.cache.max.bytes", 10485760);

        StreamsBuilder b = new StreamsBuilder();
        b.stream("orders-streams", Consumed.with(Serdes.String(), Serdes.String()))
                .map((k, v) -> {
                    String[] p = v.split(",");           // "north,10"
                    return KeyValue.pair(p[0], Long.parseLong(p[1]));
                })
                .groupByKey(Grouped.with(Serdes.String(), Serdes.Long()))
                .windowedBy(TimeWindows.ofSizeWithNoGrace(Duration.ofMinutes(1)))
                .aggregate(
                        () -> 0L,                        // 每个窗口的初始值
                        (region, amount, sum) -> sum + amount,
                        // 窗口状态存的值/键类型擦除后推断不出来，必须显式给 Serde；
                        // 少了 withValueSerde 会在启动时报 "Please specify a value serde"
                        Materialized.<String, Long, WindowStore<Bytes, byte[]>>as("gmv-store")
                                .withKeySerde(Serdes.String())
                                .withValueSerde(Serdes.Long()))
                // 只在窗口关闭时输出最终值，而不是每来一条就更新一次
                .suppress(Suppressed.untilWindowCloses(Suppressed.BufferConfig.unbounded()))
                .toStream()
                .map((windowedKey, sum) ->
                        KeyValue.pair(windowedKey.key(), String.valueOf(sum)))
                .to("gmv-streams", Produced.with(Serdes.String(), Serdes.String()));

        KafkaStreams streams = new KafkaStreams(b.build(), props);
        streams.start();
        Runtime.getRuntime().addShutdownHook(new Thread(streams::close));
    }
}