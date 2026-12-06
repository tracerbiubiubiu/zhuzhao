//go:build integration

package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/casbin/casbin/v3"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/handler"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
	ticketsvc "github.com/tracerbiubiubiu/zhuzhao/internal/service/ticket"
)

// Real JSON binding -> service -> SQL; synthetic database fixture only.
func TestConfigStableTargetHTTP(t *testing.T) {
	ctx := context.Background()
	tr := repository.NewTicketRepo(testPool)
	dr := repository.NewDictRepo(testPool)
	ts := ticketsvc.NewTicketService(testPool, tr, repository.NewOrgRepo(testPool), resource.NewRegistry(), nil, nil, nil, nil, nil)
	th := handler.NewTicketHandler(ts, nil, ticketsvc.NewDispatchService(repository.NewAssignmentRuleRepo(testPool), ts, nil))
	dh := handler.NewDictHandler(service.NewDictService(dr, slog.New(slog.NewTextHandler(io.Discard, nil))))
	r := gin.New()
	// Use real ticket route names, a live grant and the epoch admitted by middleware.
	code := fmt.Sprintf("http_cfg_%d", time.Now().UnixNano())
	var userID, epoch int64
	require.NoError(t, testPool.QueryRow(ctx, `INSERT INTO users(username,password,employee_no,real_name,status) VALUES($1,'synthetic',$2,$1,1) RETURNING id,session_epoch`, code, fmt.Sprint(time.Now().UnixNano())).Scan(&userID, &epoch))
	_, err := testPool.Exec(ctx, `WITH r AS (INSERT INTO roles(code,name,priority) VALUES($1,$1,60) RETURNING id) INSERT INTO user_roles(user_id,role_id) SELECT $2,id FROM r`, code, userID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := testPool.Exec(ctx, `DELETE FROM casbin_rule WHERE ptype='p' AND v0=$1`, "role::"+code)
		require.NoError(t, err)
		_, err = testPool.Exec(ctx, `DELETE FROM user_roles WHERE user_id=$1`, userID)
		require.NoError(t, err)
		_, err = testPool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
		require.NoError(t, err)
		_, err = testPool.Exec(ctx, `DELETE FROM roles WHERE code=$1`, code)
		require.NoError(t, err)
	})
	const modelFile = "../../configs/casbin_model.conf"
	modelText, err := os.ReadFile(modelFile)
	require.NoError(t, err)
	enforcer, err := casbin.NewSyncedEnforcer(modelFile)
	require.NoError(t, err)
	roles := service.NewRBACService(repository.NewRoleRepo(testPool), repository.NewUserRepo(testPool), repository.NewMenuRepo(testPool), enforcer)
	group := r.Group("/api/v1")
	group.Use(func(c *gin.Context) {
		c.Set("userID", userID)
		c.Set("session_epoch", epoch)
		c.Next()
	}, middleware.CasbinAuthWithDefinition(enforcer, roles, nil, string(modelText)))
	for path, handle := range map[string]gin.HandlerFunc{
		"/ticket-types":                th.CreateTicketType,
		"/ticket-types/update":         th.UpdateTicketType,
		"/ticket-types/fields/replace": th.ReplaceTicketTypeFields,
		"/ticket-types/delete":         th.DeleteTicketType,
		"/ticket-templates":            th.CreateTicketTemplate,
		"/ticket-templates/update":     th.UpdateTicketTemplate,
		"/ticket-templates/delete":     th.DeleteTicketTemplate,
		"/assignment-rules":            th.CreateAssignmentRule,
		"/assignment-rules/delete":     th.DeleteAssignmentRule,
		"/assignment-rules/enabled":    th.UpdateAssignmentRuleEnabled,
	} {
		group.POST(path, handle)
		_, err = enforcer.AddPolicy("role::"+code, "/api/v1"+path, "POST")
		require.NoError(t, err)
		_, err = testPool.Exec(ctx, `INSERT INTO casbin_rule(ptype,v0,v1,v2) VALUES('p',$1,$2,'POST')`, "role::"+code, "/api/v1"+path)
		require.NoError(t, err)
	}
	r.POST("/dict-items", dh.CreateItem)
	r.POST("/dict-items/update", dh.UpdateItem)
	r.POST("/dicts/update", dh.UpdateType)
	post := func(path, body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(body)))
		require.Equal(t, want, w.Code, w.Body.String())
	}
	old, err := ts.CreateTicketType(ctx, &model.CreateTicketTypeRequest{Code: code, Name: "old"})
	require.NoError(t, err)
	require.NoError(t, tr.DeleteTicketType(ctx, code))
	current, err := ts.CreateTicketType(ctx, &model.CreateTicketTypeRequest{Code: code, Name: "new"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = tr.DeleteTicketType(ctx, code) })
	for _, path := range []string{"/api/v1/ticket-types/update", "/api/v1/ticket-types/fields/replace", "/api/v1/ticket-types/delete"} {
		post(path, fmt.Sprintf(`{"code":%q,"id":"%d","version":1,"name":"old draft","states":["open","assigned","closed"],"transitions":{"open":["assigned"],"assigned":["closed"],"closed":["open"]},"fields":[]}`, code, old.ID), 409)
	}
	got, err := tr.GetTicketType(ctx, code)
	require.NoError(t, err)
	require.Equal(t, current.ID, got.ID)
	require.Equal(t, "new", got.Name)
	post("/api/v1/ticket-types/update", fmt.Sprintf(`{"code":%q,"id":"%d","version":1,"name":"new draft"}`, code, current.ID), 200)
	orgCode := code + "_org"
	var orgID int64
	require.NoError(t, testPool.QueryRow(ctx, `INSERT INTO organizations(code,name,path) VALUES($1,$2,$3::ltree) RETURNING id`, orgCode, orgCode, orgCode).Scan(&orgID))
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) })
	template := &model.TicketTemplate{Code: code, Name: "old", TypeCode: code, OrgID: orgID, OrgPath: orgCode, DefaultPriority: 3, DefaultFields: json.RawMessage(`{}`)}
	require.NoError(t, tr.CreateTicketTemplate(ctx, template))
	oldTemplateID := template.ID
	require.NoError(t, tr.DeleteTicketTemplate(ctx, code))
	template.Name = "new"
	require.NoError(t, tr.CreateTicketTemplate(ctx, template))
	t.Cleanup(func() { _ = tr.DeleteTicketTemplate(ctx, code) })
	for _, path := range []string{"/api/v1/ticket-templates/update", "/api/v1/ticket-templates/delete"} {
		post(path, fmt.Sprintf(`{"code":%q,"id":"%d","version":1,"name":"old draft"}`, code, oldTemplateID), 409)
	}
	templateRead, err := tr.GetTicketTemplate(ctx, code)
	require.NoError(t, err)
	require.Equal(t, template.ID, templateRead.ID)
	require.Equal(t, "new", templateRead.Name)
	post("/api/v1/ticket-templates/update", fmt.Sprintf(`{"code":%q,"id":"%d","version":1,"name":"new draft"}`, code, template.ID), 200)
	// Middleware retains the admitted epoch while the live user is revoked.
	ruleBody := fmt.Sprintf(`{"type_code":%q,"target_org":"%d"}`, code, orgID)
	post("/api/v1/assignment-rules", ruleBody, 200)
	var ruleID int64
	require.NoError(t, testPool.QueryRow(ctx, `SELECT id FROM assignment_rules WHERE type_code=$1`, code).Scan(&ruleID))
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM assignment_rules WHERE id=$1`, ruleID) })
	_, err = testPool.Exec(ctx, `UPDATE users SET session_epoch=session_epoch+1 WHERE id=$1`, userID)
	require.NoError(t, err)
	for path, body := range map[string]string{
		"/ticket-types":                fmt.Sprintf(`{"code":%q,"name":"new"}`, code+"_stale"),
		"/ticket-types/update":         fmt.Sprintf(`{"code":%q,"name":"stale"}`, code),
		"/ticket-types/fields/replace": fmt.Sprintf(`{"code":%q,"fields":[]}`, code),
		"/ticket-types/delete":         fmt.Sprintf(`{"code":%q}`, code),
		"/ticket-templates":            fmt.Sprintf(`{"code":%q,"type_code":%q,"name":"stale","org_id":"%d"}`, code+"_stale", code, orgID),
		"/ticket-templates/update":     fmt.Sprintf(`{"code":%q,"name":"stale"}`, code),
		"/ticket-templates/delete":     fmt.Sprintf(`{"code":%q}`, code),
		"/assignment-rules":            ruleBody,
		"/assignment-rules/delete":     fmt.Sprintf(`{"id":"%d"}`, ruleID),
		"/assignment-rules/enabled":    fmt.Sprintf(`{"id":"%d","enabled":false}`, ruleID),
	} {
		post("/api/v1"+path, body, 403)
	}
	got, err = tr.GetTicketType(ctx, code)
	require.NoError(t, err)
	require.Equal(t, "new draft", got.Name)
	require.EqualValues(t, 2, got.Version)
	var active, count int
	require.NoError(t, testPool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE enabled),count(*) FROM assignment_rules WHERE type_code=$1`, code).Scan(&active, &count))
	require.Equal(t, 1, active)
	require.Equal(t, 1, count)
	dict := &model.DictType{Code: code, Name: "old", Enabled: true}
	require.NoError(t, dr.CreateType(ctx, dict))
	oldID := dict.ID
	require.NoError(t, dr.DeleteTypeByCode(ctx, code))
	dict = &model.DictType{Code: code, Name: "new", Enabled: true, Remark: "parent remark"}
	require.NoError(t, dr.CreateType(ctx, dict))
	t.Cleanup(func() { _ = dr.DeleteTypeByCode(ctx, code) })
	post("/dict-items", fmt.Sprintf(`{"type_code":%q,"type_id":"%d","code":"normal","label":"Normal"}`, code, oldID), 409)
	post("/dict-items", fmt.Sprintf(`{"type_code":%q,"type_id":"%d","code":"normal","label":"Normal","remark":"item remark"}`, code, dict.ID), 200)
	items, _, err := dr.ListItems(ctx, 1, 20, code)
	require.NoError(t, err)
	require.Len(t, items, 1)
	for _, suffix := range []string{"", `,"remark":""`} {
		post("/dicts/update", fmt.Sprintf(`{"id":"%d","name":"new","version":%d%s}`, dict.ID, dict.Version, suffix), 200)
		post("/dict-items/update", fmt.Sprintf(`{"id":"%d","label":"Normal","version":%d%s}`, items[0].ID, items[0].Version, suffix), 200)
		expected := "parent remark"
		if suffix != "" {
			expected = ""
		}
		var remark string
		require.NoError(t, testPool.QueryRow(ctx, `SELECT remark FROM dict_types WHERE id=$1`, dict.ID).Scan(&remark))
		require.Equal(t, expected, remark)
		read, _, err := dr.ListItems(ctx, 1, 20, code)
		require.NoError(t, err)
		if suffix == "" {
			require.Equal(t, "item remark", read[0].Remark)
		} else {
			require.Empty(t, read[0].Remark)
		}
		dict.Version++
		items[0].Version++
	}
}
