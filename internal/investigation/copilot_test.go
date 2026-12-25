package investigation

import (
	"context"
	"os"
	"testing"
	"time"
)

// Opt-in only. Ping the local SDK runtime without a user session or model prompt.
func TestCopilotRuntime(t *testing.T) {
	if os.Getenv("ASKBOX_TEST_COPILOT") != "1" || os.Getenv("COPILOT_CLI_PATH") == "" {
		t.Skip("requires explicit ASKBOX_TEST_COPILOT=1 and COPILOT_CLI_PATH")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	client := sdkClient(t.TempDir())
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Stop(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := client.Ping(ctx, "askbox-runtime-check"); err != nil {
		t.Fatal(err)
	}
}
