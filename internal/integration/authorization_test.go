package integration

import (
	"bytes"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/leg100/otf/internal"
	"github.com/leg100/otf/internal/authz"
	otfhttp "github.com/leg100/otf/internal/http"
	"github.com/leg100/otf/internal/resource"
	"github.com/leg100/otf/internal/run"
	"github.com/leg100/otf/internal/runner"
	"github.com/leg100/otf/internal/state"
	"github.com/leg100/otf/internal/tfeapi"
	"github.com/leg100/otf/internal/user"
	"github.com/leg100/otf/internal/variable"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// apiRequest sends a request to the daemon's API and returns the response's
// status code and body.
func (s *testDaemon) apiRequest(t *testing.T, method, path string, header http.Header, body []byte) (int, string) {
	t.Helper()

	path, query, _ := strings.Cut(path, "?")
	req, err := http.NewRequestWithContext(t.Context(), method, s.LocalURL(path)+"?"+query, bytes.NewReader(body))
	require.NoError(t, err)
	for k, v := range header {
		req.Header[k] = v
	}
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(got)
}

func bearer(token []byte) http.Header {
	return http.Header{"Authorization": {"Bearer " + string(token)}}
}

// TestAuthorization_SignedURLs tests endpoints to which access is granted via a
// signed URL.
func TestAuthorization_SignedURLs(t *testing.T) {
	integrationTest(t)

	daemon, org, ctx := setup(t)
	ws := daemon.createWorkspace(t, ctx, org)
	otherWorkspace := daemon.createWorkspace(t, ctx, org)
	cv := daemon.createConfigurationVersion(t, ctx, ws, nil)
	sv, err := daemon.State.CreateStateVersion(ctx, state.CreateStateVersionOptions{
		WorkspaceID: ws.ID,
		Serial:      new(int64),
	})
	require.NoError(t, err)

	// create a user without access to any organization
	outsider, outsiderCtx := daemon.createUserCtx(t)
	_, outsiderToken := daemon.createToken(t, outsiderCtx, outsider)

	t.Run("refuse unsigned URLs", func(t *testing.T) {
		for path, method := range map[string]string{
			"configuration-versions/" + cv.ID.String() + "/upload": "PUT",
			"state-versions/" + sv.ID.String() + "/upload":         "PUT",
			"runs/run-123/logs/plan":                               "GET",
		} {
			code, body := daemon.apiRequest(t, method, tfeapi.APIPrefixV2+path, bearer(outsiderToken), nil)
			assert.Equal(t, 401, code, "%s: %s", path, body)
		}
	})

	t.Run("cannot use signed URL for another resource", func(t *testing.T) {
		// Obtain an upload URL for a config version in one workspace...
		_, ownerToken := daemon.createToken(t, ctx, nil)
		code, body := daemon.apiRequest(t, "POST",
			tfeapi.APIPrefixV2+"workspaces/"+ws.ID.String()+"/configuration-versions",
			bearer(ownerToken),
			[]byte(`{"data":{"type":"configuration-versions","attributes":{"auto-queue-runs":false}}}`),
		)
		require.Equal(t, 201, code, body)
		_, uploadURL, found := strings.Cut(body, `"upload-url":"`)
		require.True(t, found, body)
		uploadURL, _, _ = strings.Cut(uploadURL, `"`)
		u, err := url.Parse(uploadURL)
		require.NoError(t, err)

		// ...and attempt to use it to upload to a config version in another.
		target := daemon.createConfigurationVersion(t, ctx, otherWorkspace, nil)
		tarball, err := internal.Pack(t.TempDir())
		require.NoError(t, err)
		code, body = daemon.apiRequest(t, "PUT", u.Path+"?id="+target.ID.String(), nil, tarball)
		// The upload succeeds, but only to the config version in the path.
		assert.Equal(t, 200, code, body)

		got, err := daemon.Configs.GetConfigVersion(ctx, target.ID)
		require.NoError(t, err)
		assert.Equal(t, target.Status, got.Status)
	})
}

// TestAuthorization_AgentToken tests that an agent can only identify itself as a
// runner belonging to the pool for which its token was issued.
func TestAuthorization_AgentToken(t *testing.T) {
	integrationTest(t)

	daemon, org, ctx := setup(t)

	pool, err := daemon.Runners.CreateAgentPool(ctx, runner.CreateAgentPoolOptions{
		Name:         "pool-1",
		Organization: org.Name,
	})
	require.NoError(t, err)
	_, token, err := daemon.Runners.CreateAgentToken(ctx, pool.ID, runner.CreateAgentTokenOptions{
		Description: "token",
	})
	require.NoError(t, err)
	agent, _ := daemon.startAgent(t, ctx, org.Name, &pool.ID, string(token))

	// start another agent in another organization
	org2 := daemon.createOrganization(t, adminCtx)
	otherAgent, _ := daemon.startAgent(t, adminCtx, org2.Name, nil, "")

	// and retrieve the server runner
	runners, err := daemon.Runners.ListRunners(adminCtx, runner.ListOptions{})
	require.NoError(t, err)
	var serverRunner *runner.RunnerMeta
	for _, r := range runners {
		if !r.IsAgent() {
			serverRunner = r
		}
	}
	require.NotNil(t, serverRunner)

	for name, tt := range map[string]struct {
		runnerID resource.TfeID
		want     int
	}{
		"itself":        {agent.ID, 200},
		"another agent": {otherAgent.ID, 401},
		"server runner": {serverRunner.ID, 401},
	} {
		t.Run(name, func(t *testing.T) {
			header := bearer(token)
			header.Set(runner.RunnerIDHeaderKey, tt.runnerID.String())
			code, body := daemon.apiRequest(t, "POST", otfhttp.APIBasePath+"/agents/status", header, []byte(`{"status":"idle"}`))
			assert.Equal(t, tt.want, code, body)
		})
	}
}

// TestAuthorization_Jobs tests that endpoints for a job are only accessible to
// that job.
func TestAuthorization_Jobs(t *testing.T) {
	integrationTest(t)

	daemon, _, ctx := setup(t)
	jobID := resource.NewTfeID(resource.JobKind)

	for name, subject := range map[string]authz.Subject{
		"another job": &runner.Job{ID: resource.NewTfeID(resource.JobKind)},
		"user":        user.NewTestUser(t),
		"runner":      &runner.RunnerMeta{},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := authz.AddSubjectToContext(ctx, subject)

			_, err := daemon.Runners.GetJob(ctx, jobID)
			assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

			_, err = daemon.Runners.AwaitJobSignal(ctx, jobID)()
			assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

			_, err = daemon.Runners.GenerateDynamicCredentialsToken(ctx, jobID, "audience")
			assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

			err = daemon.Runners.FinishJob(ctx, jobID, runner.FinishJobOptions{Status: runner.JobFinished})
			assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)
		})
	}
}

// TestAuthorization_SensitiveVariables tests that the values of sensitive
// variables are only accessible to the job carrying out the run.
func TestAuthorization_SensitiveVariables(t *testing.T) {
	integrationTest(t)

	daemon, org, ctx := setup(t)
	ws := daemon.createWorkspace(t, ctx, org)
	daemon.createVariable(t, ctx, ws, &variable.CreateVariableOptions{
		Key:       new("password"),
		Value:     new("secret"),
		Category:  new(variable.CategoryEnv),
		Sensitive: new(true),
	})
	cv := daemon.createAndUploadConfigurationVersion(t, ctx, ws, nil)
	r := daemon.createRun(t, ctx, ws, cv, nil)

	job := &runner.Job{
		ID:           resource.NewTfeID(resource.JobKind),
		RunID:        r.ID,
		WorkspaceID:  ws.ID,
		Organization: org.Name,
		Phase:        run.PlanPhase,
	}
	otherJob := *job
	otherJob.RunID = resource.NewTfeID(resource.RunKind)

	owner, err := authz.SubjectFromContext(ctx)
	require.NoError(t, err)

	for name, tt := range map[string]struct {
		subject authz.Subject
		want    string
	}{
		"job":                 {job, "secret"},
		"job for another run": {&otherJob, ""},
		"owner":               {owner, ""},
		"site admin":          {&user.SiteAdmin, ""},
	} {
		t.Run(name, func(t *testing.T) {
			vars, err := daemon.Variables.ListEffectiveVariables(authz.AddSubjectToContext(ctx, tt.subject), r.ID)
			require.NoError(t, err)
			require.Len(t, vars, 1)
			assert.Equal(t, "password", vars[0].Key)
			assert.Equal(t, tt.want, vars[0].Value)
		})
	}
}

// TestAuthorization_Outsider tests that a user without access to an organization
// is refused access to its resources.
func TestAuthorization_Outsider(t *testing.T) {
	integrationTest(t)

	daemon, org, ctx := setup(t)
	ws := daemon.createWorkspace(t, ctx, org)
	cv := daemon.createAndUploadConfigurationVersion(t, ctx, ws, nil)
	r := daemon.createRun(t, ctx, ws, cv, nil)
	mod := daemon.createModule(t, ctx, org)

	_, ctx = daemon.createUserCtx(t)

	_, err := daemon.Organizations.GetOrganizationToken(ctx, org.Name)
	assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

	_, err = daemon.Organizations.ListOrganizationTokens(ctx, org.Name)
	assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

	_, err = daemon.Modules.ListProviders(ctx, org.Name)
	assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

	if latest := mod.Latest(); latest != nil {
		_, err = daemon.Modules.GetModuleInfo(ctx, latest.ID)
		assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)
	}

	_, err = daemon.Runs.ListTriggeredRunIDs(ctx, r.ID)
	assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

	_, err = daemon.Workspaces.GetWorkspacePolicy(ctx, ws.ID)
	assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)

	err = daemon.GithubApp.DeleteInstallation(ctx, 123)
	assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)
}

// TestAuthorization_ListPoolRunners tests that only members of the organization
// owning an agent pool can list its runners.
func TestAuthorization_ListPoolRunners(t *testing.T) {
	integrationTest(t)

	daemon, org, ctx := setup(t)
	pool, err := daemon.Runners.CreateAgentPool(ctx, runner.CreateAgentPoolOptions{
		Name:         "pool-1",
		Organization: org.Name,
	})
	require.NoError(t, err)

	// owner of organization can list runners
	_, err = daemon.Runners.ListRunners(ctx, runner.ListOptions{PoolID: &pool.ID})
	assert.NoError(t, err)

	// owner of another organization cannot
	other, otherCtx := daemon.createUserCtx(t)
	_ = daemon.createOrganization(t, otherCtx)
	_, otherCtx = daemon.getUserCtx(t, adminCtx, other.Username)

	_, err = daemon.Runners.ListRunners(otherCtx, runner.ListOptions{PoolID: &pool.ID})
	assert.ErrorIs(t, err, internal.ErrAccessNotPermitted)
}
