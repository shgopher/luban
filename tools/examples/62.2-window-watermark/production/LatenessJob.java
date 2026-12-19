import java.io.Serializable;
import java.util.ArrayList;
import java.util.List;

import org.apache.flink.streaming.api.datastream.DataStream;
import org.apache.flink.streaming.api.datastream.SingleOutputStreamOperator;
import org.apache.flink.streaming.api.environment.StreamExecutionEnvironment;
import org.apache.flink.streaming.api.functions.source.SourceFunction;
import org.apache.flink.streaming.api.functions.windowing.ProcessWindowFunction;
import org.apache.flink.streaming.api.watermark.Watermark;
import org.apache.flink.streaming.api.windowing.assigners.TumblingEventTimeWindows;
import org.apache.flink.streaming.api.windowing.time.Time;
import org.apache.flink.streaming.api.windowing.windows.TimeWindow;
import org.apache.flink.util.Collector;
import org.apache.flink.util.OutputTag;

/**
 * 62.2 生产版失败路径 / 可退演示：
 * 同一批 12 条事件、水位延迟 0（每来一条就把水位推到它的事件时间），
 * 只改 allowedLateness（0s vs 5s），观察：
 *   1) [0,10) 会不会接收迟到数据（count 2 → 3）；
 *   注：这里不按用户分 key（keyBy 常量），一个窗口就是全部事件的总数，和原理版对得上；
 *   Flink 的 keyed window 会按用户各算各的，数字不能直接和原理版的单窗口总数比。
 *   2) 超出允许迟到的事件是否进入了 side output（A9）。
 *
 * 用户自定义 source 逐条发元素并立刻发水位，避免 fromElements 一次读完、
 * 水位只在结尾出现，那样“迟到”根本演示不出来。
 *
 * 参数：allowedLateness 秒数（0 或 5）。
 */
public class LatenessJob {

    public static class Ev implements Serializable {
        public String id;
        public String user;
        public int ts;

        public Ev() {
        }

        public Ev(String id, String user, int ts) {
            this.id = id;
            this.user = user;
            this.ts = ts;
        }
    }

    // 与原理版完全相同的 12 条事件，按到达顺序排列。
    private static final Ev[] EVENTS = {
            new Ev("A2", "A", 2),
            new Ev("A4", "A", 4),
            new Ev("A14", "A", 14),
            new Ev("A11", "A", 11),
            new Ev("B3", "B", 3),
            new Ev("B12", "B", 12),
            new Ev("A19", "A", 19),
            new Ev("A21", "A", 21),
            new Ev("B22", "B", 22),
            new Ev("A9", "A", 9),
            new Ev("A33", "A", 33),
            new Ev("B35", "B", 35)
    };

    public static void main(String[] args) throws Exception {
        long lateness = args.length > 0 ? Long.parseLong(args[0]) : 0L;

        StreamExecutionEnvironment env = StreamExecutionEnvironment.getExecutionEnvironment();
        env.setParallelism(1);

        DataStream<Ev> src = env.addSource(new SourceFunction<Ev>() {
            @Override
            public void run(SourceContext<Ev> ctx) {
                int maxTs = Integer.MIN_VALUE;
                for (Ev e : EVENTS) {
                    maxTs = Math.max(maxTs, e.ts);
                    ctx.collectWithTimestamp(e, e.ts * 1000L);
                    // 水位延迟 0：每处理完一条，就把水位推到当前最大事件时间
                    ctx.emitWatermark(new Watermark(maxTs * 1000L));
                }
                // 流结束：水位推到无穷大，把剩下的窗口全部触发
                ctx.emitWatermark(new Watermark(Long.MAX_VALUE));
            }

            @Override
            public void cancel() {
            }
        }).returns(Ev.class);

        OutputTag<Ev> lateTag = new OutputTag<Ev>("late") {
        };

        SingleOutputStreamOperator<String> windows = src
                .keyBy(e -> "all")
                .window(TumblingEventTimeWindows.of(Time.seconds(10)))
                .allowedLateness(Time.seconds(lateness))
                .sideOutputLateData(lateTag)
                .process(new ProcessWindowFunction<Ev, String, String, TimeWindow>() {
                    @Override
                    public void process(String key, Context ctx, Iterable<Ev> elements, Collector<String> out) {
                        int count = 0;
                        List<String> ids = new ArrayList<>();
                        for (Ev e : elements) {
                            count++;
                            ids.add(e.id);
                        }
                        String wm = ctx.currentWatermark() == Long.MAX_VALUE
                                ? "MAX"
                                : (ctx.currentWatermark() / 1000) + "s";
                        out.collect(String.format(
                                "WINDOW [%d,%d) count=%d ids=%s watermark=%s",
                                ctx.window().getStart() / 1000, ctx.window().getEnd() / 1000,
                                count, ids, wm));
                    }
                });

        windows.print("WIN");
        windows.getSideOutput(lateTag)
                .map(e -> String.format("LATE id=%s user=%s ts=%ds", e.id, e.user, e.ts))
                .print("LATE");

        env.execute("62.2-lateness-" + lateness);
    }
}