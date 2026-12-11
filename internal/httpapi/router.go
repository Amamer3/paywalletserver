package httpapi

import (
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"paywallet/internal/admin"
	"paywallet/internal/auth"
	"paywallet/internal/config"
	"paywallet/internal/deposit"
	"paywallet/internal/httpapi/middleware"
	"paywallet/internal/notify"
	"paywallet/internal/transfer"
	"paywallet/internal/wallet"
)

type Deps struct {
	Cfg      *config.Config
	Auth     *auth.Service
	Wallet   *wallet.Service
	Deposit  *deposit.Service
	Transfer *transfer.Service
	Admin    *admin.Service
	Notify   *notify.Notifier
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)

	origins := d.Cfg.CORSOrigins
	if len(origins) == 0 {
		origins = []string{}
	}
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   origins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Paystack-Signature"},
		AllowCredentials: true,
	}))

	authH := &AuthHandlers{Auth: d.Auth}
	walletH := &WalletHandlers{Wallet: d.Wallet}
	depositH := &DepositHandlers{Deposit: d.Deposit}
	transferH := &TransferHandlers{Transfer: d.Transfer}
	webhookH := &WebhookHandlers{Cfg: d.Cfg, Deposit: d.Deposit, Transfer: d.Transfer, Notify: d.Notify}
	adminH := &AdminHandlers{Admin: d.Admin}

	r.Post("/api/webhook/paystack", webhookH.Paystack)

	r.Get("/api/scalar/openapi.json", serveOpenAPI)
	r.Get("/api/scalar", serveScalarHTML)

	if d.Cfg.IsDev() {
		r.Get("/deposit-paystack-demo", serveDepositDemo)
	}

	r.Route("/api", func(api chi.Router) {
		api.Use(middleware.RateLimit(15*time.Minute, 100, func(r *http.Request) string {
			return "api:" + middleware.ClientIP(r)
		}))

		api.Route("/auth", func(ar chi.Router) {
			authLim := middleware.RateLimit(15*time.Minute, 5, func(r *http.Request) string {
				return "auth:" + middleware.ClientIP(r)
			})
			verifyLim := middleware.RateLimit(15*time.Minute, 5, func(r *http.Request) string {
				return "v2fa:" + middleware.ClientIP(r)
			})
			ar.With(authLim).Post("/send-phone-otp", authH.SendPhoneOTP)
			ar.With(authLim).Post("/register", authH.Register)
			ar.With(authLim).Post("/bootstrap-admin", authH.BootstrapAdmin)
			ar.With(authLim).Post("/login", authH.Login)
			ar.With(verifyLim).Post("/verify-2fa", authH.Verify2FA)
			ar.Post("/refresh", authH.Refresh)

			ar.Group(func(pr chi.Router) {
				pr.Use(middleware.Authenticate(d.Cfg))
				pr.Post("/logout", authH.Logout)
				pr.Post("/setup-2fa", authH.Setup2FA)
				pr.Post("/confirm-2fa", authH.Confirm2FA)
				pr.With(middleware.Require2FA(d.Auth)).Post("/disable-2fa", authH.Disable2FA)
			})
		})

		api.Group(func(secured chi.Router) {
			// JWT only — 2FA is optional and enforced at login when the user has enabled it.
			secured.Use(middleware.Authenticate(d.Cfg))

			secured.Get("/wallet/balance", walletH.Balance)
			secured.Get("/wallet/transactions", walletH.Transactions)

			depLim := middleware.RateLimit(time.Hour, 10, func(r *http.Request) string {
				u := middleware.UserFromContext(r.Context())
				if u != nil {
					return "dep:" + u.ID
				}
				return "dep:" + middleware.ClientIP(r)
			})
			secured.With(depLim).Post("/deposit/initiate", depositH.Initiate)
			secured.With(depLim).Post("/deposit/verify", depositH.Verify)

			trLim := middleware.RateLimit(time.Hour, 5, func(r *http.Request) string {
				u := middleware.UserFromContext(r.Context())
				if u != nil {
					return "trf:" + u.ID
				}
				return "trf:" + middleware.ClientIP(r)
			})
			secured.With(trLim).Post("/transfer/initiate", transferH.Initiate)
			secured.Get("/transfer/history", transferH.History)
			secured.Get("/transfer/{id}", transferH.Get)
		})

		api.Route("/admin", func(ad chi.Router) {
			ad.Use(middleware.Authenticate(d.Cfg))
			ad.Use(middleware.RequireAdmin)
			ad.Get("/dashboard", adminH.Dashboard)
			ad.Get("/users", adminH.Users)
			ad.Get("/reconciliation", adminH.Reconciliation)
			ad.Post("/reconciliation/run", adminH.RunReconciliation)
			ad.Get("/transfers/pending", adminH.PendingTransfers)
			ad.Post("/transfers/{id}/resolve", adminH.ResolveTransfer)
			ad.Post("/users/{id}/suspend", adminH.SuspendUser)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "Not found"})
	})
	return r
}

func serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	b, err := os.ReadFile("api/openapi.json")
	if err != nil {
		WriteJSON(w, http.StatusNotFound, map[string]string{"error": "OpenAPI not found"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func serveScalarHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!DOCTYPE html>
<html><head><title>PayWallet API</title>
<meta charset="utf-8"/><meta name="viewport" content="width=device-width, initial-scale=1"/>
</head><body>
<script id="api-reference" data-url="/api/scalar/openapi.json"></script>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
</body></html>`))
}

func serveDepositDemo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(depositDemoHTML))
}

const depositDemoHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Paystack deposit demo</title>
  <script src="https://js.paystack.co/v1/inline.js"></script>
  <style>
    body { font-family: system-ui, sans-serif; max-width: 28rem; margin: 2rem auto; padding: 0 1rem; }
    label { display: block; margin-top: 0.75rem; font-size: 0.875rem; }
    input { width: 100%; box-sizing: border-box; margin-top: 0.25rem; padding: 0.5rem; }
    button { margin-top: 1rem; padding: 0.6rem 1rem; cursor: pointer; }
    .hint { color: #555; font-size: 0.8rem; margin-top: 1rem; }
    #status { margin-top: 1rem; white-space: pre-wrap; font-size: 0.875rem; }
  </style>
</head>
<body>
  <h1>Deposit (Paystack popup)</h1>
  <p>This page POSTs to <code>/api/deposit/initiate</code> then opens Paystack Inline.</p>
  <label>Access token (JWT)<input id="token" type="password" autocomplete="off" placeholder="Bearer access token" /></label>
  <label>Amount (GHS)<input id="amount" type="text" value="1.00" inputmode="decimal" /></label>
  <button type="button" id="pay">Pay with Paystack</button>
  <p id="status"></p>
  <p class="hint">Requires a JWT for a user with 2FA enabled.</p>
  <script>
    function setStatus(msg) { document.getElementById('status').textContent = msg; }
    document.getElementById('pay').onclick = async function () {
      var token = document.getElementById('token').value.trim();
      var amountGHS = document.getElementById('amount').value.trim();
      if (!token) { setStatus('Paste your JWT access token.'); return; }
      setStatus('Creating deposit…');
      try {
        var r = await fetch('/api/deposit/initiate', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token },
          body: JSON.stringify({ amountGHS: amountGHS }),
        });
        var data = await r.json().catch(function () { return {}; });
        if (!r.ok) { setStatus('API error ' + r.status + ': ' + (data.error || JSON.stringify(data))); return; }
        if (typeof PaystackPop === 'undefined') { setStatus('Paystack inline.js did not load.'); return; }
        var handler = PaystackPop.setup({
          key: data.publicKey, email: data.email, amount: data.amountPesewas,
          currency: data.currency || 'GHS', ref: data.reference, channels: ['card'],
          callback: function (response) {
            setStatus('Confirming with API…');
            fetch('/api/deposit/verify', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token },
              body: JSON.stringify({ reference: response.reference }),
            }).then(function (r) { return r.json().then(function (j) { return { ok: r.ok, j: j }; }); })
              .then(function (x) {
                if (!x.ok) { setStatus('Verify failed: ' + (x.j.error || JSON.stringify(x.j))); return; }
                setStatus('Done. Balance: ' + x.j.formatted + ' (' + x.j.outcome + ').');
              }).catch(function (e) { setStatus(String(e && e.message ? e.message : e)); });
          },
          onClose: function () { setStatus('Paystack window closed.'); },
        });
        handler.openIframe();
        setStatus('Paystack popup opened.');
      } catch (e) { setStatus(String(e && e.message ? e.message : e)); }
    };
  </script>
</body>
</html>`
