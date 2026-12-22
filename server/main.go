package main

import (
	"fmt"
	"os"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/os/gctx"

	"gandi.icu/agent-desk/internal/bootstrap"
	"gandi.icu/agent-desk/internal/cmd"
)

func main() {
	ctx := gctx.GetInitCtx()
	bootstrap.LoadEnvFile()
	if err := bootstrap.UseEmbeddedConfig(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "%+v\n", err)
		os.Exit(1)
	}
	cmd.Main.Run(ctx)
}
