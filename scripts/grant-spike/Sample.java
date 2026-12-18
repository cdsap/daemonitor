import java.lang.management.ManagementFactory;

class Sample {
    static byte[] retained;
    public static void main(String[] args) throws Exception {
        var memory = ManagementFactory.getMemoryMXBean();
        for (int size : new int[]{1, 9, 33}) {
            retained = new byte[size << 20];
            if (size != 9) System.gc();
            Thread.sleep(500);
            var heap = memory.getHeapMemoryUsage();
            System.out.println(heap.getUsed()+" "+heap.getCommitted()+" "+heap.getMax());
            if (System.in.read() < 0) break;
        }
    }
}
