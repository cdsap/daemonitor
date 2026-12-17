import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.lang.management.ManagementFactory;
import java.nio.file.Files;
import java.nio.file.Path;
import sun.jvmstat.monitor.MonitoredHost;
import sun.jvmstat.monitor.MonitoredVm;
import sun.jvmstat.monitor.Monitor;
import sun.jvmstat.monitor.VmIdentifier;

/** Disposable #902 control. Internal jvmstat is a reference reader, not a Store dependency. */
public class HeapProbe {
    private static volatile byte[] retained;

    public static void main(String[] args) throws Exception {
        if (args[0].equals("fixture")) {
            // Only this disposable JVM's own counter file is exposed to the controller.
            System.out.println(ProcessHandle.current().pid());
            System.out.flush();
            var input = new BufferedReader(new InputStreamReader(System.in));
            String line;
            while ((line = input.readLine()) != null) {
                retained = new byte[Integer.parseInt(line) * 1024 * 1024];
                System.gc();
                Thread.sleep(300); // Let the periodic perfdata sampler catch up after GC.
                System.out.println(ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getUsed());
                System.out.flush();
            }
            return;
        }
        Path file = Path.of(args[1]);
        if (!Files.exists(file)) {
            System.out.println("missing");
            return;
        }
        // The file protocol reads a supplied file, without Attach, jcmd or JMX.
        var id = new VmIdentifier(file.toUri().toString());
        var host = MonitoredHost.getMonitoredHost(id);
        MonitoredVm vm = host.getMonitoredVm(id, 0);
        try {
            long used = 0;
            // G1 young eden/survivor and old space. No RSS or configured limit fallback.
            for (String name : new String[] {
                    "sun.gc.generation.0.space.0.used",
                    "sun.gc.generation.0.space.1.used",
                    "sun.gc.generation.1.space.0.used"}) {
                Monitor counter = vm.findByName(name);
                if (counter == null || !(counter.getValue() instanceof Long value) || value < 0) {
                    System.out.println("unsupported");
                    return;
                }
                used = Math.addExact(used, value);
            }
            System.out.println(used);
        } finally {
            host.detach(vm);
        }
    }
}
