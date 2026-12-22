package bootstrap

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/genv"
)

const defaultDatabaseGroup = "default"

// ConfigureDatabase applies deployment-specific environment overrides before
// the first database call and verifies that the configured database is usable.
func ConfigureDatabase(ctx context.Context) error {
	node, err := databaseConfigNode(ctx)
	if err != nil {
		return err
	}
	if err = gdb.SetConfigGroup(defaultDatabaseGroup, gdb.ConfigGroup{node}); err != nil {
		return gerror.Wrap(err, "configure GoFrame database")
	}
	if _, err = g.DB().Query(ctx, "SELECT 1"); err != nil {
		return gerror.Wrap(err, "connect to AgentDesk database")
	}
	return nil
}

func databaseConfigNode(ctx context.Context) (gdb.ConfigNode, error) {
	var (
		config = g.Cfg()
		prefix = "database.default."
		node   = gdb.ConfigNode{
			Type:                 config.MustGet(ctx, prefix+"type").String(),
			Host:                 envOrDefault("DB_HOST", config.MustGet(ctx, prefix+"host").String()),
			Port:                 envOrDefault("DB_PORT", config.MustGet(ctx, prefix+"port").String()),
			User:                 strings.TrimSpace(genv.Get("DB_USER").String()),
			Pass:                 genv.Get("DB_PASSWORD").String(),
			Name:                 envOrDefault("DB_NAME", config.MustGet(ctx, prefix+"name").String()),
			Protocol:             config.MustGet(ctx, prefix+"protocol", "tcp").String(),
			Namespace:            envOrDefault("DB_SCHEMA", config.MustGet(ctx, prefix+"namespace").String()),
			Timezone:             envOrDefault("DB_TIMEZONE", config.MustGet(ctx, prefix+"timezone").String()),
			Role:                 gdb.Role(config.MustGet(ctx, prefix+"role", string(gdb.RoleMaster)).String()),
			Debug:                config.MustGet(ctx, prefix+"debug").Bool(),
			MaxIdleConnCount:     config.MustGet(ctx, prefix+"maxIdle").Int(),
			MaxOpenConnCount:     config.MustGet(ctx, prefix+"maxOpen").Int(),
			MaxConnLifeTime:      config.MustGet(ctx, prefix+"maxLifeTime").Duration(),
			MaxIdleConnTime:      config.MustGet(ctx, prefix+"maxIdleTime", "0s").Duration(),
			QueryTimeout:         config.MustGet(ctx, prefix+"queryTimeout").Duration(),
			ExecTimeout:          config.MustGet(ctx, prefix+"execTimeout").Duration(),
			TranTimeout:          config.MustGet(ctx, prefix+"tranTimeout").Duration(),
			PrepareTimeout:       config.MustGet(ctx, prefix+"prepareTimeout", "0s").Duration(),
			CreatedAt:            config.MustGet(ctx, prefix+"createdAt").String(),
			UpdatedAt:            config.MustGet(ctx, prefix+"updatedAt").String(),
			DeletedAt:            config.MustGet(ctx, prefix+"deletedAt").String(),
			TimeMaintainDisabled: config.MustGet(ctx, prefix+"timeMaintainDisabled", false).Bool(),
		}
	)
	if genv.Contains("DB_DEBUG") {
		node.Debug = genv.Get("DB_DEBUG").Bool()
	}
	if node.Host == "" || node.Port == "" || node.Name == "" ||
		node.User == "" || node.Namespace == "" {
		return gdb.ConfigNode{}, gerror.New(
			"database configuration requires DB_HOST, DB_PORT, DB_NAME, DB_USER and DB_SCHEMA",
		)
	}
	if node.Namespace == "public" {
		return gdb.ConfigNode{}, gerror.New("DB_SCHEMA must be an application schema, not public")
	}
	if node.Type == "" || node.Protocol == "" || node.Role == "" ||
		node.MaxIdleConnCount < 1 || node.MaxOpenConnCount < 1 ||
		node.MaxConnLifeTime <= 0 || node.QueryTimeout <= 0 ||
		node.ExecTimeout <= 0 || node.TranTimeout <= 0 ||
		node.CreatedAt == "" || node.UpdatedAt == "" || node.DeletedAt == "" {
		return gdb.ConfigNode{}, gerror.New(
			"database.default contains incomplete pool, timeout or automatic-time configuration",
		)
	}
	return node, nil
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(genv.Get(key).String()); value != "" {
		return value
	}
	return strings.TrimSpace(fallback)
}
