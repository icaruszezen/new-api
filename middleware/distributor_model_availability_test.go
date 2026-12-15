package middleware

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDistributeModelAvailability(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prevTranslate := common.TranslateMessage
	require.NoError(t, i18n.Init())
	common.TranslateMessage = i18n.T
	t.Cleanup(func() { common.TranslateMessage = prevTranslate })

	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
	previousCache := common.MemoryCacheEnabled
	previousSQLitePath := common.SQLitePath
	previousMaster := common.IsMasterNode
	autoGroups := setting.AutoGroups2JsonString()
	usableGroups := setting.UserUsableGroups2JSONString()
	groupRatios := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMain, previousLog)
		common.MemoryCacheEnabled = previousCache
		common.SQLitePath = previousSQLitePath
		common.IsMasterNode = previousMaster
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(autoGroups))
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(usableGroups))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(groupRatios))
	})

	t.Setenv("SQL_DSN", "")
	t.Setenv("LOG_SQL_DSN", "")
	common.SQLitePath = ":memory:"
	common.IsMasterNode = false
	require.NoError(t, model.InitDB())
	db := model.DB
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))

	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["default","vip"]`))
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":1}`))

	for _, channel := range []*model.Channel{
		{Group: "default", Models: "online", Status: common.ChannelStatusEnabled},
		{Group: "default", Models: "auto-paused", Status: common.ChannelStatusAutoDisabled},
		{Group: "vip", Models: "deepseek-flash", Status: common.ChannelStatusManuallyDisabled},
		{Group: "private", Models: "private-only", Status: common.ChannelStatusEnabled},
	} {
		channel.Type = constant.ChannelTypeOpenAI
		channel.Key = "routing-test"
		require.NoError(t, db.Create(channel).Error)
		require.NoError(t, channel.AddAbilities(db))
	}

	for _, cache := range []bool{false, true} {
		common.MemoryCacheEnabled = cache
		model.InitChannelCache()
		for _, tc := range []struct {
			name, group, model, path string
			status                   int
			lookupFailure            bool
		}{
			{name: "unknown", group: "default", model: "unknown", status: http.StatusNotFound},
			{name: "other group only", path: "/v1/messages", group: "default", model: "private-only", status: http.StatusNotFound},
			{name: "manually disabled", path: "/v1/messages", group: "vip", model: "deepseek-flash", status: http.StatusServiceUnavailable},
			{name: "automatically disabled", group: "default", model: "auto-paused", status: http.StatusServiceUnavailable},
			{name: "enabled", group: "auto", model: "online", status: http.StatusNoContent},
			{name: "lookup error", group: "auto", model: "unknown", status: http.StatusServiceUnavailable, lookupFailure: true},
		} {
			t.Run(fmt.Sprintf("cache=%t/%s", cache, tc.name), func(t *testing.T) {
				if tc.lookupFailure {
					failNext := true
					queries := db.Callback().Query()
					abilityTable := db.NamingStrategy.TableName("Ability")
					const callback = "test:fail_first_route_lookup"
					require.NoError(t, queries.Before("gorm:query").Register(callback, func(tx *gorm.DB) {
						if failNext && tx.Statement.Table == abilityTable {
							failNext = false
							tx.AddError(errors.New("channel lookup failed"))
						}
					}))
					t.Cleanup(func() {
						require.NoError(t, queries.Remove(callback))
					})
				}

				path := tc.path
				if path == "" {
					path = "/v1/chat/completions"
				}
				router := gin.New()
				router.Use(func(c *gin.Context) {
					common.SetContextKey(c, constant.ContextKeyUserGroup, tc.group)
					common.SetContextKey(c, constant.ContextKeyUsingGroup, tc.group)
					c.Next()
				}, Distribute())
				router.POST(path, func(c *gin.Context) {
					c.Status(http.StatusNoContent)
				})

				body := fmt.Sprintf(`{"model":%q}`, tc.model)
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				assert.Equal(t, tc.status, rec.Code, rec.Body.String())
			})
		}
	}
}
