package etherscan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNew(t *testing.T) {
	cli := New("TEST_API_KEY")
	assert.NotNil(t, cli)

	// Test with options
	mockTimeout := time.Second * 20
	mockBaseUrl := "https://api.etherscan.io/v2/api/test"
	mockVerbose := true
	cliWithOpts := New("TEST_API_KEY", Options{
		Timeout: mockTimeout,
		BaseUrl: mockBaseUrl,
		Verbose: mockVerbose,
	})
	assert.NotNil(t, cliWithOpts)
}

// newAnsweringClient returns a client whose server gives every request the same answer.
func newAnsweringClient(t *testing.T, status int, contentType, body string) Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New("TEST_API_KEY", Options{Timeout: 5 * time.Second, BaseUrl: srv.URL})
}

func callErr[Req, Resp any](call func(context.Context, Req) (*Resp, error)) error {
	var req Req
	_, err := call(context.Background(), req)
	return err
}

// Callers read the result as soon as err is nil, so an answer that decodes to nothing must be an error.
func TestClient_AnswerWithoutResult(t *testing.T) {
	answers := []struct {
		name        string
		status      int
		contentType string
		body        string
	}{
		{"HTML error page", http.StatusBadGateway, "text/html", "<html>502 Bad Gateway</html>"},
		{"HTML with status 200", http.StatusOK, "text/html", "<html>Maintenance</html>"},
		{"JSON null", http.StatusOK, "application/json", "null"},
		{"empty JSON body", http.StatusOK, "application/json", ""},
		{"no content", http.StatusNoContent, "application/json", ""},
	}
	for _, answer := range answers {
		cli := newAnsweringClient(t, answer.status, answer.contentType, answer.body)
		errs := map[string]error{
			"GetNormalTransactionsByAddress":      callErr(cli.GetNormalTransactionsByAddress),
			"GetERC20TokenTransferByAddress":      callErr(cli.GetERC20TokenTransferByAddress),
			"GetContractABI":                      callErr(cli.GetContractABI),
			"GetContractSourceCode":               callErr(cli.GetContractSourceCode),
			"GetContractCreatorTxInfo":            callErr(cli.GetContractCreatorTxInfo),
			"VerifySourceCode":                    callErr(cli.VerifySourceCode),
			"CheckVerifyStatus":                   callErr(cli.CheckVerifyStatus),
			"GetGasOracle":                        callErr(cli.GetGasOracle),
			"GetEventLogsByAddress":               callErr(cli.GetEventLogsByAddress),
			"GetEventLogsByTopics":                callErr(cli.GetEventLogsByTopics),
			"GetEventLogsByAddressFilterByTopics": callErr(cli.GetEventLogsByAddressFilterByTopics),
		}
		for method, err := range errs {
			t.Run(answer.name+"/"+method, func(t *testing.T) {
				assert.ErrorContains(t, err, strconv.Itoa(answer.status))
			})
		}
	}
}

// Etherscan explains a refusal in a JSON body, so that body is a result whatever the HTTP status.
func TestClient_JSONAnswerIsDecoded(t *testing.T) {
	answers := []struct {
		name   string
		status int
		body   string
		want   StringResp
	}{
		{"success", http.StatusOK, `{"status":"1","message":"OK","result":"[]"}`, StringResp{Status: 1, Message: "OK", Result: "[]"}},
		{"refusal with an error status", http.StatusServiceUnavailable, `{"status":"0","message":"NOTOK","result":"rate limit"}`, StringResp{Message: "NOTOK", Result: "rate limit"}},
	}
	for _, answer := range answers {
		t.Run(answer.name, func(t *testing.T) {
			cli := newAnsweringClient(t, answer.status, "application/json", answer.body)

			resp, err := cli.GetContractABI(context.Background(), GetContractABIReq{})

			assert.NoError(t, err)
			assert.Equal(t, &answer.want, resp)
		})
	}
}
