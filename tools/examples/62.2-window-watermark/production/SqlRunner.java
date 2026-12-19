
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;

import org.apache.flink.api.common.RuntimeExecutionMode;
import org.apache.flink.streaming.api.environment.StreamExecutionEnvironment;
import org.apache.flink.table.api.ResultKind;
import org.apache.flink.table.api.bridge.java.StreamTableEnvironment;
import org.apache.flink.table.api.TableResult;
import org.apache.flink.types.Row;
import org.apache.flink.util.CloseableIterator;

/**
 * 62.2 生产版 SQL 执行器：把一个 .sql 文件按分号拆成若干条语句，
 * 依次交给 Flink Table API 执行；遇到 SELECT 就把结果行打印出来。
 *
 * 这样做的目的不是造一个框架，而是让正文里的 SQL 片段（可抄）与
 * 真实回显（可验）来自同一份文件：正文贴出来的 SQL 就是这里执行的 SQL。
 */
public class SqlRunner {

    public static void main(String[] args) throws Exception {
        if (args.length == 0) {
            System.err.println("用法：SqlRunner <file.sql> [file2.sql ...]");
            System.exit(2);
        }
        for (String file : args) {
            System.out.println("\n=== " + Path.of(file).getFileName() + " ===");
            runFile(file);
        }
    }

    private static void runFile(String file) throws Exception {
        List<String> statements = splitStatements(Files.readString(Path.of(file), StandardCharsets.UTF_8));
        StreamExecutionEnvironment env = StreamExecutionEnvironment.getExecutionEnvironment();
        env.setParallelism(1);
        // execution.runtime-mode 必须在创建 TableEnvironment 之前定下，后面 SET 改不动
        for (String stmt : statements) {
            String normalized = stmt.replace(" ", "").replace("'", "").toLowerCase();
            if (normalized.startsWith("setexecution.runtime-mode=batch")) {
                env.setRuntimeMode(RuntimeExecutionMode.BATCH);
            }
        }
        StreamTableEnvironment tEnv = StreamTableEnvironment.create(env);

        for (String stmt : statements) {
            String trimmed = stmt.trim();
            if (trimmed.toUpperCase().startsWith("SET ")) {
                // SET 'key' = 'value'：Table API 的 Java 入口不认 SET 语句，改写到配置里
                String body = trimmed.substring(4).trim();
                String[] kv = body.split("=", 2);
                String key = kv[0].trim().replace("'", "");
                String value = kv[1].trim().replace("'", "");
                if (!key.equals("execution.runtime-mode")) {
                    tEnv.getConfig().set(key, value);
                }
                continue;
            }
            TableResult result = tEnv.executeSql(stmt);
            if (result.getResultKind() == ResultKind.SUCCESS_WITH_CONTENT) {
                String[] names = result.getResolvedSchema().getColumnNames().toArray(new String[0]);
                System.out.println(String.join(" | ", names));
                try (CloseableIterator<Row> rows = result.collect()) {
                    boolean showKind = System.getenv("SHOW_KIND") != null;
                    while (rows.hasNext()) {
                        Row row = rows.next();
                        List<String> cells = new ArrayList<>();
                        for (int i = 0; i < row.getArity(); i++) {
                            cells.add(String.valueOf(row.getField(i)));
                        }
                        String line = String.join(" | ", cells);
                        System.out.println(showKind ? row.getKind() + " " + line : line);
                    }
                }
            }
        }
    }

    /** 按分号拆语句；SQL 里没有带分号的字符串字面量，够这个示例用。 */
    private static List<String> splitStatements(String text) {
        List<String> out = new ArrayList<>();
        StringBuilder cur = new StringBuilder();
        for (String line : text.split("\n")) {
            String stripped = line.trim();
            if (stripped.startsWith("--")) {
                continue;
            }
            cur.append(line).append("\n");
            if (stripped.endsWith(";")) {
                String s = cur.toString().trim();
                out.add(s.substring(0, s.length() - 1));
                cur.setLength(0);
            }
        }
        if (!cur.toString().trim().isEmpty()) {
            out.add(cur.toString().trim());
        }
        return out;
    }
}