package poll_test

import (
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/poll"
)

func TestBazelWorkspaceDirectory(t *testing.T) {
	in := "-jar /x/A-server.jar --workspace_directory=/private/tmp/ws --product_name=Bazel"
	if got := poll.BazelWorkspaceDirectory(in); got != "/private/tmp/ws" {
		t.Fatalf("got %q", got)
	}
	quoted := `-jar /x/A-server.jar --workspace_directory="/tmp/my ws" --product_name=Bazel`
	if got := poll.BazelWorkspaceDirectory(quoted); got != "/tmp/my ws" {
		t.Fatalf("quoted got %q", got)
	}
}

func TestParseJVMArgsParity(t *testing.T) {
	args := poll.ParseJVMArgs("java -Xmx4096m -Xms512m -XX:+UseG1GC -cp x.jar Main")
	if args.MaxHeapMB == nil || *args.MaxHeapMB != 4096 {
		t.Fatalf("max=%v", args.MaxHeapMB)
	}
	if args.MinHeapMB == nil || *args.MinHeapMB != 512 {
		t.Fatalf("min=%v", args.MinHeapMB)
	}
	if args.GC == nil || *args.GC != "G1" {
		t.Fatalf("gc=%v", args.GC)
	}
}

func TestIsNonInteractive(t *testing.T) {
	if !poll.IsNonInteractive("./gradlew build --non-interactive") {
		t.Fatal("expected non-interactive")
	}
	if poll.IsNonInteractive("./gradlew build") {
		t.Fatal("expected interactive")
	}
}

func TestBazelDirectories(t *testing.T) {
	out, install := poll.BazelDirectories([]string{"java", "--output_base=/cache/with spaces", `--install_base=C:\bazel\install`, "--other=ignored"})
	if out != "/cache/with spaces" || install != `C:\bazel\install` {
		t.Fatalf("directories = %q, %q", out, install)
	}
	out, install = poll.BazelDirectories([]string{"java", "--output_base_other=/wrong"})
	if out != "" || install != "" {
		t.Fatalf("unexpected directories = %q, %q", out, install)
	}
}
