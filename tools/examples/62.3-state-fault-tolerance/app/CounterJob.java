package demo;

import org.apache.flink.api.common.state.ListState;
import org.apache.flink.api.common.state.ListStateDescriptor;
import org.apache.flink.api.common.state.ValueState;
import org.apache.flink.api.common.state.ValueStateDescriptor;
import org.apache.flink.api.common.typeinfo.Types;
import org.apache.flink.api.java.utils.ParameterTool;
import org.apache.flink.configuration.Configuration;
import org.apache.flink.contrib.streaming.state.EmbeddedRocksDBStateBackend;
import org.apache.flink.runtime.state.FunctionInitializationContext;
import org.apache.flink.runtime.state.FunctionSnapshotContext;
import org.apache.flink.streaming.api.CheckpointingMode;
import org.apache.flink.streaming.api.checkpoint.CheckpointedFunction;
import org.apache.flink.streaming.api.datastream.DataStream;
import org.apache.flink.streaming.api.environment.StreamExecutionEnvironment;
import org.apache.flink.streaming.api.functions.KeyedProcessFunction;
import org.apache.flink.streaming.api.functions.source.RichSourceFunction;
import org.apache.flink.util.Collector;

import java.io.BufferedReader;
import java.io.FileReader;

/**
 * 62.3 生产版作业：文件源（Operator State 记 offset）→ keyBy → Keyed State 计数（RocksDB）。
 *
 * 参数：
 *   --input    输入文件，每行一个 key（A / B）
 *   --interval checkpoint 间隔（毫秒）
 *   --timeout  单次 checkpoint 超时（毫秒）
 *   --ckp      checkpoint 目录（file://...）
 *   --version  v1 正常；v2 是故意写错的升级版（输出 +1000），用来看回滚
 */
public class CounterJob {

    public static void main(String[] args) throws Exception {
        ParameterTool p = ParameterTool.fromArgs(args);
        String input = p.get("input", "/work/data/events.txt");
        long interval = p.getLong("interval", 5000L);
        long timeout = p.getLong("timeout", 60000L);
        String ckp = p.get("ckp", "file:///ckp/checkpoints");
        String version = p.get("version", "v1");

        StreamExecutionEnvironment env = StreamExecutionEnvironment.getExecutionEnvironment();
        env.setParallelism(1);
        env.enableCheckpointing(interval, CheckpointingMode.EXACTLY_ONCE);
        env.setStateBackend(new EmbeddedRocksDBStateBackend(true));
        env.getCheckpointConfig().setCheckpointStorage(ckp);
        env.getCheckpointConfig().setMinPauseBetweenCheckpoints(1000L);
        env.getCheckpointConfig().setCheckpointTimeout(timeout);
        env.getCheckpointConfig().setMaxConcurrentCheckpoints(1);

        DataStream<String> lines = env.addSource(new FileLineSource(input));
        lines.keyBy(line -> line.trim(), Types.STRING)
                .process(new Counter(version))
                .print("OUT");

        env.execute("state-fault-demo-" + version);
    }

    /** 文件源：用 Operator State（ListState）记住自己读到了第几行。 */
    public static class FileLineSource extends RichSourceFunction<String> implements CheckpointedFunction {
        private final String path;
        private transient ListState<Long> offsetState;
        private volatile boolean running = true;
        private long offset = 0L;
        private long emitted = 0L;

        public FileLineSource(String path) {
            this.path = path;
        }

        @Override
        public void initializeState(FunctionInitializationContext ctx) throws Exception {
            offsetState = ctx.getOperatorStateStore()
                    .getListState(new ListStateDescriptor<>("line-offset", Long.class));
            if (ctx.isRestored()) {
                for (Long v : offsetState.get()) {
                    offset = v;
                    break;
                }
                System.out.println("SOURCE restored offset=" + offset);
            } else {
                System.out.println("SOURCE fresh start offset=0");
            }
        }

        @Override
        public void snapshotState(FunctionSnapshotContext ctx) throws Exception {
            offsetState.clear();
            offsetState.add(offset);
            System.out.println("SOURCE snapshot offset=" + offset);
        }

        @Override
        public void run(SourceContext<String> ctx) throws Exception {
            try (BufferedReader br = new BufferedReader(new FileReader(path))) {
                for (long i = 0; i < offset; i++) {
                    if (br.readLine() == null) {
                        break;
                    }
                }
                emitted = offset;
                String line;
                while (running && (line = br.readLine()) != null) {
                    synchronized (ctx.getCheckpointLock()) {
                        ctx.collect(line);
                        offset++;
                    }
                    emitted++;
                    if (emitted % 10 == 0) {
                        System.out.println("SOURCE emitted lines=" + emitted + " offset=" + offset);
                    }
                    Thread.sleep(500L);
                }
            }
            System.out.println("SOURCE reached EOF offset=" + offset + ", keep job running");
            while (running) {
                Thread.sleep(1000L);
            }
        }

        @Override
        public void cancel() {
            running = false;
        }
    }

    /** 计数算子：Keyed State（ValueState）存每个 key 的次数，每 2 秒打一次 STATE 心跳。 */
    public static class Counter extends KeyedProcessFunction<String, String, String> {
        private final String version;
        private transient ValueState<Long> count;
        private transient ValueState<Boolean> timerSet;

        public Counter(String version) {
            this.version = version;
        }

        @Override
        public void open(Configuration parameters) {
            count = getRuntimeContext().getState(new ValueStateDescriptor<>("count", Types.LONG));
            timerSet = getRuntimeContext().getState(new ValueStateDescriptor<>("timerSet", Types.BOOLEAN));
        }

        private long shown(Long cur) {
            long v = (cur == null) ? 0L : cur;
            // v2 是故意写错的升级版：输出整体偏移 +1000，用来验证 savepoint 回滚
            return "v2".equals(version) ? v + 1000L : v;
        }

        @Override
        public void processElement(String key, Context ctx, Collector<String> out) throws Exception {
            Long cur = count.value();
            cur = (cur == null) ? 1L : cur + 1L;
            count.update(cur);
            out.collect("COUNT " + key + "=" + shown(cur));
            if (timerSet.value() == null) {
                ctx.timerService().registerProcessingTimeTimer(
                        ctx.timerService().currentProcessingTime() + 2000L);
                timerSet.update(true);
            }
        }

        @Override
        public void onTimer(long timestamp, OnTimerContext ctx, Collector<String> out) throws Exception {
            out.collect("STATE " + ctx.getCurrentKey() + "=" + shown(count.value()));
            timerSet.clear();
            ctx.timerService().registerProcessingTimeTimer(timestamp + 2000L);
            timerSet.update(true);
        }
    }
}