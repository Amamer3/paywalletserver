package store

import (
	"encoding/json"
	"time"
)

type Role string

const (
	RoleUser  Role = "USER"
	RoleAdmin Role = "ADMIN"
)

type TransactionType string

const (
	TxDeposit    TransactionType = "DEPOSIT"
	TxWithdrawal TransactionType = "WITHDRAWAL"
)

type TransactionStatus string

const (
	TxPending  TransactionStatus = "PENDING"
	TxSuccess  TransactionStatus = "SUCCESS"
	TxFailed   TransactionStatus = "FAILED"
	TxReversed TransactionStatus = "REVERSED"
)

type MomoNetwork string

const (
	MomoMTN        MomoNetwork = "MTN"
	MomoTelecel    MomoNetwork = "TELECEL"
	MomoAirtelTigo MomoNetwork = "AIRTELTIGO"
)

type TransferStatus string

const (
	TransferInitiated TransferStatus = "INITIATED"
	TransferPending   TransferStatus = "PENDING"
	TransferSuccess   TransferStatus = "SUCCESS"
	TransferFailed    TransferStatus = "FAILED"
	TransferReversed  TransferStatus = "REVERSED"
)

type User struct {
	ID                 string
	Email              string
	Phone              string
	FullName           string
	PasswordHash       string
	Role               Role
	TwoFASecret        *string
	TwoFAEnabled       bool
	TwoFAVerified      bool
	IsActive           bool
	TotpFailedAttempts int
	TotpLockedUntil    *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type Wallet struct {
	ID             string
	UserID         string
	BalancePesewas int
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Transaction struct {
	ID                  string
	UserID              string
	Type                TransactionType
	AmountPesewas       int
	BalanceAfterPesewas int
	Status              TransactionStatus
	PaystackReference   *string
	Description         *string
	Metadata            json.RawMessage
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type Transfer struct {
	ID                  string         `json:"id"`
	UserID              string         `json:"userId"`
	AmountPesewas       int            `json:"amountPesewas"`
	MomoNumber          string         `json:"momoNumber"`
	MomoNetwork         MomoNetwork    `json:"momoNetwork"`
	RecipientCode       *string        `json:"recipientCode,omitempty"`
	PaystackTransferRef *string        `json:"paystackTransferRef,omitempty"`
	TransferCode        *string        `json:"transferCode,omitempty"`
	Status              TransferStatus `json:"status"`
	FailureReason       *string        `json:"failureReason,omitempty"`
	ResolvedAt          *time.Time     `json:"resolvedAt,omitempty"`
	CreatedAt           time.Time      `json:"createdAt"`
	UpdatedAt           time.Time      `json:"updatedAt"`
	TransactionID       *string        `json:"transactionId,omitempty"`
}

type RefreshToken struct {
	ID        string
	UserID    string
	Token     string
	ExpiresAt time.Time
	CreatedAt time.Time
}

type ReconciliationLog struct {
	ID                     string
	PaystackBalancePesewas int
	DBWalletTotalPesewas   int
	DiscrepancyPesewas     int
	Flagged                bool
	Note                   *string
	CheckedAt              time.Time
}

type UserListItem struct {
	ID             string
	Email          string
	Phone          string
	FullName       string
	Role           Role
	IsActive       bool
	CreatedAt      time.Time
	BalancePesewas *int
}

type PendingTransferItem struct {
	Transfer
	UserEmail    string `json:"userEmail"`
	UserFullName string `json:"userFullName"`
}
