#!/bin/bash
# Run against the expanded Store app with a JDK installed.
set -eu
contents=$(cd "${1:?Expected path to Daemonitor.app}/Contents" && pwd -P)
work=$(mktemp -d)
trap 'rm -f "$work/Probe.java" "$work/load.log"; rmdir "$work"' EXIT
cat > "$work/Probe.java" <<'JAVA'
import java.sql.DriverManager;
import com.sun.jna.Native;
class Probe {
    public static void main(String[] args) throws Exception {
        if (Native.POINTER_SIZE != 8) throw new AssertionError("JNA");
        Class.forName("org.sqlite.JDBC");
        try (var db = DriverManager.getConnection("jdbc:sqlite::memory:");
             var statement = db.createStatement();
             var rows = statement.executeQuery("select sqlite_version()")) {
            if (!rows.next()) throw new AssertionError("SQLite");
            System.out.println("SQLite " + rows.getString(1));
        }
    }
}
JAVA
appdir="$contents/app"
options=()
while IFS= read -r option; do
    case "$option" in
        java-options=-Dorg.sqlite.*|java-options=-Djna.*)
            option=${option#java-options=}
            options+=("${option//\$APPDIR/$appdir}") ;;
    esac
done < "$contents/app/Daemonitor.cfg"
java "${options[@]}" -Xlog:library=info:file="$work/load.log" -cp "$contents/app/*" "$work/Probe.java"
for library in libsqlitejdbc.dylib libjnidispatch.jnilib; do
    grep -F "Loaded library $contents/Frameworks/$library," "$work/load.log"
done
