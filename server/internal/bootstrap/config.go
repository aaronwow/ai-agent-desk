package bootstrap

import (
	"context"

	configassets "gandi.icu/agent-desk/manifest/config"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

// UseEmbeddedConfig makes the configuration compiled into the binary the
// fallback of the default configuration adapter. A file found on disk (working
// directory, config/, manifest/config/ or GF_GCFG_PATH) or named by
// GF_GCFG_FILE takes precedence, so local development keeps reading
// manifest/config/config.yaml and a deployment may mount a complete file. A
// file named explicitly by GF_GCFG_FILE that does not exist is an error rather
// than a silent fallback. Call it before anything reads configuration.
func UseEmbeddedConfig(ctx context.Context) error {
	adapter, ok := g.Cfg().GetAdapter().(*gcfg.AdapterFile)
	if !ok {
		return nil
	}
	return installEmbeddedConfig(ctx, adapter, gcfg.DefaultConfigFileName, configassets.Default)
}

func installEmbeddedConfig(
	ctx context.Context,
	adapter *gcfg.AdapterFile,
	defaultFileName string,
	content string,
) error {
	fileName := adapter.GetFileName()
	if adapter.Available(ctx, fileName) {
		return nil
	}
	if fileName != defaultFileName {
		return gerror.Newf("configuration file %q was not found", fileName)
	}
	adapter.SetContent(content, fileName)
	return nil
}
