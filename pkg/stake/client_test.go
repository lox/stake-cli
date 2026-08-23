package stake

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/shopspring/decimal"
)

func TestFetchCashBalancesNormalizesStakeResponses(t *testing.T) {
	requestPaths := make([]string, 0, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestPaths = append(requestPaths, r.URL.Path)

		if got := r.Header.Get("Stake-Session-Token"); got != "initial-token" {
			t.Fatalf("expected initial token header, got %q", got)
		}

		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/api/user":
			if err := json.NewEncoder(w).Encode(User{Email: "account@example.test", Username: "sample-user", AccountType: "individual"}); err != nil {
				t.Fatalf("encoding user response: %v", err)
			}
		case "/api/asx/cash":
			if err := json.NewEncoder(w).Encode(map[string]float64{
				"settledCash":                       1234.56,
				"postedBalance":                     1234.56,
				"tradeSettlement":                   12.34,
				"buyingPower":                       1200.01,
				"pendingBuys":                       50.5,
				"pendingBids":                       10,
				"settlementHold":                    5.25,
				"pendingWithdrawals":                25,
				"cashAvailableForWithdrawal":        1100,
				"cashAvailableForWithdrawalRaw":     1100,
				"cashAvailableForTransfer":          1090,
				"cashAvailableForWithdrawalHold":    20,
				"clearingCash":                      30,
				"cashAvailableForExpressWithdrawal": 1085,
			}); err != nil {
				t.Fatalf("encoding ASX cash response: %v", err)
			}
		case "/api/users/accounts/cash":
			if err := json.NewEncoder(w).Encode(map[string]float64{
				"cashBalance":                       250.75,
				"cashAvailableForWithdrawal":        200.5,
				"cashAvailableForTransfer":          190.25,
				"cashAvailableForTrade":             180.75,
				"pendingWithdrawalAmount":           15.5,
				"pendingFundingAmount":              8.25,
				"unsettledSellsAmount":              9.5,
				"pendingOrdersAmount":               11.75,
				"liquidCash":                        175.5,
				"transferHoldAmount":                4.5,
				"cashAvailableForExpressWithdrawal": 199.25,
			}); err != nil {
				t.Fatalf("encoding US cash response: %v", err)
			}
		default:
			t.Fatalf("unexpected request path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient(Config{
		BaseURL:      server.URL,
		SessionToken: "initial-token",
	}, log.New(io.Discard))

	balances, err := client.FetchCashBalances(context.Background())
	if err != nil {
		t.Fatalf("FetchCashBalances returned error: %v", err)
	}

	if want := []string{"/api/user", "/api/asx/cash", "/api/users/accounts/cash"}; !reflect.DeepEqual(requestPaths, want) {
		t.Fatalf("unexpected request paths: got %v want %v", requestPaths, want)
	}

	if len(balances) != 2 {
		t.Fatalf("expected 2 balances, got %d", len(balances))
	}

	asx := balances[0]
	if asx.Market != CashMarketASX {
		t.Fatalf("expected first balance market %q, got %q", CashMarketASX, asx.Market)
	}
	if asx.Currency != "AUD" {
		t.Fatalf("expected first balance currency AUD, got %q", asx.Currency)
	}
	if !asx.PostedBalance.Equal(decimal.RequireFromString("1234.56")) {
		t.Fatalf("expected first balance posted balance 1234.56, got %s", asx.PostedBalance)
	}
	if !asx.CashAvailableForExpressWithdrawal.Equal(decimal.RequireFromString("1085")) {
		t.Fatalf("expected first balance express withdrawal 1085, got %s", asx.CashAvailableForExpressWithdrawal)
	}

	us := balances[1]
	if us.Market != CashMarketUS {
		t.Fatalf("expected second balance market %q, got %q", CashMarketUS, us.Market)
	}
	if us.Currency != "USD" {
		t.Fatalf("expected second balance currency USD, got %q", us.Currency)
	}
	if !us.SettledCash.Equal(decimal.RequireFromString("250.75")) {
		t.Fatalf("expected second balance settled cash 250.75, got %s", us.SettledCash)
	}
	if !us.BuyingPower.Equal(decimal.RequireFromString("180.75")) {
		t.Fatalf("expected second balance buying power 180.75, got %s", us.BuyingPower)
	}
	if !us.PendingWithdrawals.Equal(decimal.RequireFromString("15.5")) {
		t.Fatalf("expected second balance pending withdrawals 15.5, got %s", us.PendingWithdrawals)
	}
	if !us.LiquidCash.Equal(decimal.RequireFromString("175.5")) {
		t.Fatalf("expected second balance liquid cash 175.5, got %s", us.LiquidCash)
	}
}

func TestValidateSessionRefreshesSessionToken(t *testing.T) {
	seenTokens := make([]string, 0, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenTokens = append(seenTokens, r.Header.Get("Stake-Session-Token"))
		if len(seenTokens) == 1 {
			w.Header().Set("Stake-Session-Token", "rotated-token")
		}
		if err := json.NewEncoder(w).Encode(User{Email: "account@example.test", Username: "sample-user", AccountType: "individual"}); err != nil {
			t.Fatalf("encoding response: %v", err)
		}
	}))
	defer server.Close()

	refreshedToken := ""
	client := NewClient(Config{
		BaseURL:      server.URL,
		SessionToken: "initial-token",
		OnSessionToken: func(token string) {
			refreshedToken = token
		},
	}, log.New(io.Discard))

	if _, err := client.ValidateSession(context.Background()); err != nil {
		t.Fatalf("ValidateSession returned error: %v", err)
	}
	if _, err := client.ValidateSession(context.Background()); err != nil {
		t.Fatalf("second ValidateSession returned error: %v", err)
	}

	if len(seenTokens) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(seenTokens))
	}
	if seenTokens[0] != "initial-token" {
		t.Fatalf("expected first request to use initial token, got %q", seenTokens[0])
	}
	if seenTokens[1] != "rotated-token" {
		t.Fatalf("expected second request to use rotated token, got %q", seenTokens[1])
	}
	if refreshedToken != "rotated-token" {
		t.Fatalf("expected callback token rotated-token, got %q", refreshedToken)
	}
}

func TestSwitchUserSendsExpectedHeadersAndRefreshesSessionToken(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++

		switch requestCount {
		case 1:
			if r.Method != http.MethodPut {
				t.Fatalf("expected PUT request, got %s", r.Method)
			}
			if r.URL.Path != "/api/user/switch" {
				t.Fatalf("expected /api/user/switch path, got %s", r.URL.Path)
			}
			if got := r.Header.Get("Stake-Session-Token"); got != "initial-token" {
				t.Fatalf("expected initial token header, got %q", got)
			}
			if got := r.Header.Get("X-Stake-Platform"); got != "WEB" {
				t.Fatalf("expected X-Stake-Platform WEB, got %q", got)
			}
			if got := r.Header.Get("X-Server-Select"); got != "AUS" {
				t.Fatalf("expected X-Server-Select AUS, got %q", got)
			}
			if got := r.Header.Get("X-Stake-Client-Version"); got != defaultStakeWebClientVersion {
				t.Fatalf("expected X-Stake-Client-Version %q, got %q", defaultStakeWebClientVersion, got)
			}
			if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
				t.Fatalf("expected JSON content type, got %q", got)
			}

			var payload struct {
				UserID string `json:"userId"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decoding switch payload: %v", err)
			}
			if payload.UserID != "target-user" {
				t.Fatalf("expected target-user payload, got %q", payload.UserID)
			}

			w.Header().Set("Stake-Session-Token", "rotated-switch-token")
			w.WriteHeader(http.StatusNoContent)
		case 2:
			if r.Method != http.MethodGet {
				t.Fatalf("expected GET request, got %s", r.Method)
			}
			if r.URL.Path != "/api/user" {
				t.Fatalf("expected /api/user path, got %s", r.URL.Path)
			}
			if got := r.Header.Get("Stake-Session-Token"); got != "rotated-switch-token" {
				t.Fatalf("expected rotated switch token header, got %q", got)
			}

			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(User{UserID: "target-user", Email: "account@example.test"}); err != nil {
				t.Fatalf("encoding validate response: %v", err)
			}
		default:
			t.Fatalf("unexpected extra request %d", requestCount)
		}
	}))
	defer server.Close()

	refreshedToken := ""
	client := NewClient(Config{
		BaseURL:      server.URL,
		SessionToken: "initial-token",
		OnSessionToken: func(token string) {
			refreshedToken = token
		},
	}, log.New(io.Discard))

	if err := client.SwitchUser(context.Background(), "target-user"); err != nil {
		t.Fatalf("SwitchUser returned error: %v", err)
	}
	if _, err := client.ValidateSession(context.Background()); err != nil {
		t.Fatalf("ValidateSession returned error: %v", err)
	}

	if refreshedToken != "rotated-switch-token" {
		t.Fatalf("expected callback token rotated-switch-token, got %q", refreshedToken)
	}
}

func TestListUsersReturnsProductConfigAndRefreshesSessionToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("expected GET request, got %s", r.Method)
		}
		if r.URL.Path != "/api/user/product/config" {
			t.Fatalf("expected /api/user/product/config path, got %s", r.URL.Path)
		}
		if got := r.Header.Get("Stake-Session-Token"); got != "initial-token" {
			t.Fatalf("expected initial token header, got %q", got)
		}

		w.Header().Set("Stake-Session-Token", "rotated-token")
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(UserList{
			ActiveUser:    "user-2",
			ActiveProduct: "AU_TRADING",
			MasterUserID:  "user-1",
			Users: []ListedUser{
				{UserID: "user-1", FirstName: "Lachlan", LastName: "Donald", AccountType: "INDIVIDUAL", Products: []ListedUserProduct{{Type: "AU_TRADING", Status: "OPEN"}}},
				{UserID: "user-2", FirstName: "Donald Family Trust", AccountType: "DISCRETIONARY_TRUST", Products: []ListedUserProduct{{Type: "AU_TRADING", Status: "OPEN"}}},
			},
		}); err != nil {
			t.Fatalf("encoding response: %v", err)
		}
	}))
	defer server.Close()

	refreshedToken := ""
	client := NewClient(Config{
		BaseURL:      server.URL,
		SessionToken: "initial-token",
		OnSessionToken: func(token string) {
			refreshedToken = token
		},
	}, log.New(io.Discard))

	users, err := client.ListUsers(context.Background())
	if err != nil {
		t.Fatalf("ListUsers returned error: %v", err)
	}
	if users.ActiveUser != "user-2" {
		t.Fatalf("expected active user user-2, got %q", users.ActiveUser)
	}
	if users.MasterUserID != "user-1" {
		t.Fatalf("expected master user user-1, got %q", users.MasterUserID)
	}
	if len(users.Users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users.Users))
	}
	if users.Users[1].AccountType != "DISCRETIONARY_TRUST" {
		t.Fatalf("expected discretionary trust account, got %q", users.Users[1].AccountType)
	}
	if refreshedToken != "rotated-token" {
		t.Fatalf("expected callback token rotated-token, got %q", refreshedToken)
	}
}

func TestConvertNYSETransactionsAssignsCommissionToFinalFill(t *testing.T) {
	client := NewClient(Config{}, log.New(io.Discard))

	orderID := "KC.85d7e69a-189a-479d-89bb-f8d822b5fbd1"
	orderNo := "KCFE030624"
	buyOrderID := "LB.30a64d22-d21e-4797-b944-28dc810b5517"
	buyOrderNo := "LBAJ146073"

	trades := client.convertNYSETransactions([]nyseTransaction{
		{
			FinTranID:     "KC.97b8729b-aec0-4362-8ae0-8b64e22cd5b1",
			FinTranTypeID: "SSAL",
			FillQty:       93,
			FillPx:        124.84,
			TranWhen:      "2023-03-09T14:30:54.771Z",
			Instrument:    &nyseInstrument{Symbol: "ABNB"},
			OrderID:       &orderID,
			OrderNo:       &orderNo,
		},
		{
			FinTranID:     "KC.24f60de6-0e56-4e3c-9ff0-f97190e569ae",
			FinTranTypeID: "SSAL",
			FillQty:       0.41575341,
			FillPx:        124.84,
			TranWhen:      "2023-03-09T14:30:54.777Z",
			Instrument:    &nyseInstrument{Symbol: "ABNB"},
			OrderID:       &orderID,
			OrderNo:       &orderNo,
		},
		{
			FinTranID:     "KC.8f406ca6-31da-4d92-9167-041e8513438b",
			FinTranTypeID: "COMM",
			FeeBase:       3,
			FeeSec:        0.09,
			FeeTaf:        0.01,
			TranAmount:    -3.1,
			TranWhen:      "2023-03-09T14:31:03.191Z",
			Instrument:    &nyseInstrument{Symbol: "ABNB"},
			OrderID:       &orderID,
			OrderNo:       &orderNo,
		},
		{
			FinTranID:     "LB.buy-fill",
			FinTranTypeID: "SPUR",
			FillQty:       10,
			FillPx:        75,
			TranWhen:      "2024-02-28T20:52:01.000Z",
			Instrument:    &nyseInstrument{Symbol: "XYZ"},
			OrderID:       &buyOrderID,
			OrderNo:       &buyOrderNo,
		},
		{
			FinTranID:     "LB.buy-comm",
			FinTranTypeID: "COMM",
			FeeBase:       3,
			TranAmount:    -3,
			TranWhen:      "2024-02-28T20:52:04.059Z",
			Instrument:    &nyseInstrument{Symbol: "XYZ"},
			OrderID:       &buyOrderID,
			OrderNo:       &buyOrderNo,
		},
	}, "personal")

	if len(trades) != 3 {
		t.Fatalf("expected 3 trades, got %d", len(trades))
	}

	if got := trades[0].Brokerage.String(); got != "0" {
		t.Fatalf("expected first partial fill brokerage 0, got %s", got)
	}

	if got := trades[1].Brokerage.String(); got != "3.1" {
		t.Fatalf("expected final fill brokerage 3.1, got %s", got)
	}

	if got := trades[2].Brokerage.String(); got != "3" {
		t.Fatalf("expected single-fill buy brokerage 3, got %s", got)
	}

	if got := trades[2].Market; got != "NYSE" {
		t.Fatalf("expected XYZ trade market NYSE, got %s", got)
	}
}

func TestConvertNYSETransactionsSkipsZeroPriceDBXBonusTrade(t *testing.T) {
	client := NewClient(Config{}, log.New(io.Discard))

	bonusOrderID := "LD.2bdb8401-9f64-4219-889a-37d128051227"
	bonusOrderNo := "LDGM153878"
	sellOrderID := "LE.fc2bf2c2-2ae3-428f-924c-c6c820b924bc"
	sellOrderNo := "LESW055615"

	trades := client.convertNYSETransactions([]nyseTransaction{
		{
			FinTranID:     "LD.6fb00137-8b85-4959-b211-a5c80ca9f5d9",
			FinTranTypeID: "SPUR",
			FillQty:       1,
			FillPx:        0,
			TranWhen:      "2024-04-26T12:25:38.104Z",
			Instrument:    &nyseInstrument{Symbol: "DBX"},
			OrderID:       &bonusOrderID,
			OrderNo:       &bonusOrderNo,
		},
		{
			FinTranID:     "LE.740eb71c-488e-4275-9169-4a9d1c4d74df",
			FinTranTypeID: "SSAL",
			FillQty:       1,
			FillPx:        23.87,
			TranWhen:      "2024-05-10T13:30:04.210Z",
			Instrument:    &nyseInstrument{Symbol: "DBX"},
			OrderID:       &sellOrderID,
			OrderNo:       &sellOrderNo,
		},
		{
			FinTranID:     "LE.e58a54c6-5c94-4db6-b0b2-0191ca58953a",
			FinTranTypeID: "COMM",
			FeeBase:       3,
			FeeSec:        0.01,
			FeeTaf:        0.01,
			TranAmount:    -3.02,
			TranWhen:      "2024-05-10T13:30:29.869Z",
			Instrument:    &nyseInstrument{Symbol: "DBX"},
			OrderID:       &sellOrderID,
			OrderNo:       &sellOrderNo,
		},
	}, "personal")

	if len(trades) != 1 {
		t.Fatalf("expected only the DBX sell trade to remain, got %d trades", len(trades))
	}

	if got := trades[0].Type; got != "SELL" {
		t.Fatalf("expected remaining DBX trade to be SELL, got %s", got)
	}

	if got := trades[0].Price.String(); got != "23.87" {
		t.Fatalf("expected DBX sell price 23.87, got %s", got)
	}

	if got := trades[0].Brokerage.String(); got != "3.02" {
		t.Fatalf("expected DBX sell brokerage 3.02, got %s", got)
	}
}
