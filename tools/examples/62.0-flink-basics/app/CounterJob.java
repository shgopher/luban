import org.apache.flink.api.common.state.ValueState;
import org.apache.flink.api.common.state.ValueStateDescriptor;
import org.apache.flink.api.common.typeinfo.Types;
import org.apache.flink.configuration.Configuration;
import org.apache.flink.streaming.api.datastream.DataStream;
import org.apache.flink.streaming.api.environment.StreamExecutionEnvironment;
import org.apache.flink.streaming.api.functions.KeyedProcessFunction;
import org.apache.flink.util.Collector;

/**
 * 62.0 生产版作业：读 socket 的每一行当一个词，按词计数，每来一条打印一次。
 *
 * 状态用 ValueState 存「这个词已经出现到第几次」。开着 checkpoint 跑，
 * TaskManager 被杀掉重启后，计数从快照里的值接着往上数，而不是从 1 重新开始。
 */
public class CounterJob {

    public static void main(String[] args) throws Exception {
        StreamExecutionEnvironment env = StreamExecutionEnvironment.getExecutionEnvironment();
        env.setParallelism(1);
        env.enableCheckpointing(5000);   // 每 5 秒打一次 checkpoint

        DataStream<String> words = env.socketTextStream("flink-jobmanager", 9999, "\n");
        words.keyBy(word -> word, Types.STRING)    // 按词分组：同一个词进同一个并行实例
             .process(new Counter())
             .print();                                // 打印到 TaskManager 的标准输出

        env.execute("62.0-word-counter");
    }

    /** KeyedProcessFunction 是「能拿到状态的算子」；K 是 key 类型，I 是输入，O 是输出。 */
    public static class Counter extends KeyedProcessFunction<String, String, String> {

        private transient ValueState<Integer> count;

        @Override
        public void open(Configuration parameters) {
            // ValueState：每个 key 存一个值。这是算子状态里最常用的一种，
            // 只有 getRuntimeContext().getState() 拿到的才是受 checkpoint 管理的那份。
            count = getRuntimeContext().getState(
                    new ValueStateDescriptor<>("count", Types.INT));
        }

        @Override
        public void processElement(String word, Context ctx, Collector<String> out)
                throws Exception {
            Integer current = count.value();
            current = (current == null) ? 1 : current + 1;
            count.update(current);       // 此刻只在内存里；靠 checkpoint 才活得过崩溃
            out.collect(word + "\t" + current);
        }
    }
}
