package etherscan

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/time/rate"
	"resty.dev/v3"
)

// Client is the interface for interacting with Etherscan API
type Client interface {
	// Account module

	GetNormalTransactionsByAddress(ctx context.Context, req GetNormalTransactionsByAddressReq) (*TransactionListResp, error)
	GetERC20TokenTransferByAddress(ctx context.Context, req GetERC20TokenTransferEventsReq) (*TokenTransferList, error)

	// Contracts module

	GetContractABI(ctx context.Context, req GetContractABIReq) (*StringResp, error)
	GetContractSourceCode(ctx context.Context, req GetContractSourceCodeReq) (*ContractSourcecodeResp, error)
	GetContractCreatorTxInfo(ctx context.Context, req GetContractCreatorTxInfoReq) (*ContractCreatorTxInfoResp, error)
	VerifySourceCode(ctx context.Context, req VerifySourceCodeReq) (resp *VerifySourceCodeResp, err error)
	CheckVerifyStatus(ctx context.Context, req CheckVerifyStatusReq) (resp *StringResp, err error)

	// Gas Tracker module

	GetGasOracle(ctx context.Context, chainID uint64) (*GasOracleResp, error)

	// Logs module

	GetEventLogsByAddress(ctx context.Context, req GetEventLogsByAddressReq) (*LogResp, error)
	GetEventLogsByTopics(ctx context.Context, req GetEventLogsByTopicsReq) (*LogResp, error)
	GetEventLogsByAddressFilterByTopics(ctx context.Context, req GetEventLogsByAddressFilterByTopicsReq) (*LogResp, error)

	Debug() Client
}

var _ Client = (*client)(nil)

// client is the concrete implementation of the Client interface
type client struct {
	resty  *resty.Client
	apiKey string
}

type Options struct {
	Timeout       time.Duration
	BaseUrl       string
	Verbose       bool
	Transport     *http.Transport
	BeforeRequest []resty.RequestMiddleware // for rate limit
}

func New(apiKey string, opts ...Options) Client {
	restyCli := resty.New()
	restyCli.SetTimeout(time.Second * 10)
	restyCli.SetBaseURL("https://api.etherscan.io/v2/api")
	restyCli.SetHeader("User-Agent", "etherscan-go-client")
	restyCli.AddRequestMiddleware(func(client *resty.Client, request *resty.Request) error {
		request.SetQueryParam("apiKey", apiKey)
		return nil
	})
	if len(opts) > 0 {
		opt := opts[0]
		restyCli.SetTimeout(opt.Timeout)
		restyCli.SetDebug(opt.Verbose)
		if opt.BaseUrl != "" {
			restyCli.SetBaseURL(opt.BaseUrl)
		}
		if opt.Transport != nil {
			restyCli.SetTransport(opt.Transport)
		}
		for _, f := range opt.BeforeRequest {
			restyCli.AddRequestMiddleware(f)
		}
	}

	return &client{
		resty:  restyCli,
		apiKey: apiKey,
	}
}

func NewWithClient(apiKey string, restyCli *resty.Client) Client {
	restyCli.AddRequestMiddleware(func(client *resty.Client, request *resty.Request) error {
		request.SetQueryParam("apiKey", apiKey)
		return nil
	})

	return &client{
		resty:  restyCli,
		apiKey: apiKey,
	}
}

// do sends req and decodes the JSON answer into T. resty reports no error when there is nothing to decode
// (a gateway's HTML error page, 204, an empty body) and leaves the result nil, so do returns the error itself.
func do[T any](req *resty.Request, method string) (*T, error) {
	var result *T
	resp, err := req.SetResult(&result).SetResultError(&result).Execute(method, "")
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, fmt.Errorf("unexpected response: %s, content type %q", resp.Status(), resp.Header().Get("Content-Type"))
	}
	return result, nil
}

func (c *client) Debug() Client {
	c.resty.SetDebug(true)
	return c
}

func FreeRateLimiter() func(client *resty.Client, req *resty.Request) error {
	// Etherscan free tier allows 3 req/s; space requests at 400ms so network
	// jitter cannot squeeze 4 arrivals into the server's 1s sliding window.
	limiter := rate.NewLimiter(rate.Every(400*time.Millisecond), 1)
	return func(client *resty.Client, req *resty.Request) error {
		if err := limiter.Wait(req.Context()); err != nil {
			return fmt.Errorf("free rate limit exceeded: %w", err)
		}
		return nil
	}
}
