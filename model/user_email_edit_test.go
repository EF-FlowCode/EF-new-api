package model

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"eflow.local/new-api/common"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUserEditEmailRejectsDuplicateAndPreservesOtherFields(t *testing.T) {
	useModelIntegrationTestDB(t, &User{})
	owner := User{Username: "email-owner", Email: "taken@example.com", AffCode: "owner"}
	editor := User{Username: "email-editor", Email: "before@example.com", AffCode: "editor", DisplayName: "before"}
	require.NoError(t, DB.Create(&owner).Error)
	require.NoError(t, DB.Create(&editor).Error)
	editor.Email, editor.DisplayName = " TAKEN@EXAMPLE.COM ", "after"
	require.ErrorIs(t, editor.Edit(false), ErrEmailAlreadyTaken)
	var stored User
	require.NoError(t, DB.First(&stored, editor.Id).Error)
	require.Equal(t, "before@example.com", stored.Email)
	require.Equal(t, "before", stored.DisplayName)

	editor.Email = " New@EXAMPLE.COM "
	require.NoError(t, editor.Edit(false))
	require.Equal(t, "new@example.com", editor.Email)
	require.Equal(t, "after", editor.DisplayName)
	editor.Email = ""
	require.NoError(t, editor.Edit(false), "an explicit clear remains supported")
}

func TestUserEditEmailConcurrentAdministrators(t *testing.T) {
	useModelIntegrationTestDB(t, &User{})
	users := []User{
		{Username: "email-admin-a", Email: "a@example.com", AffCode: "admina"},
		{Username: "email-admin-b", Email: "b@example.com", AffCode: "adminb"},
	}
	for i := range users {
		require.NoError(t, DB.Create(&users[i]).Error)
	}
	// Several rounds make overlapping empty-gap claims (and therefore InnoDB
	// deadlock victims) likely; the loser must still get the business error.
	for round := 0; round < 8; round++ {
		target := fmt.Sprintf("target-%d@example.com", round)
		start := make(chan struct{})
		results := make(chan error, len(users))
		for i := range users {
			user := users[i]
			user.Email = target
			go func(user User) {
				<-start
				results <- user.Edit(false)
			}(user)
		}
		close(start)
		wins := 0
		for range users {
			select {
			case err := <-results:
				if err == nil {
					wins++
				} else {
					require.ErrorIs(t, err, ErrEmailAlreadyTaken, "round %d", round)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("concurrent email edits did not finish")
			}
		}
		require.Equal(t, 1, wins, "round %d", round)
		count, err := CountUsersByEmail(target)
		require.NoError(t, err)
		require.EqualValues(t, 1, count, "round %d", round)
	}
}

func TestIsMySQLDeadlockOnlyMatchesDeadlockVictims(t *testing.T) {
	require.True(t, isMySQLDeadlock(fmt.Errorf("wrapped: %w", &mysqlDriver.MySQLError{Number: 1213})))
	require.False(t, isMySQLDeadlock(&mysqlDriver.MySQLError{Number: 1062}))
	require.False(t, isMySQLDeadlock(errors.New("Error 1213")))
}

func TestUserEditEmailCaseOnlyChangeIsStoredWithoutClaimingLegacyDuplicate(t *testing.T) {
	useModelIntegrationTestDB(t, &User{})
	editor := User{Username: "email-case-editor", Email: "Legacy@Example.com", AffCode: "case1"}
	duplicate := User{Username: "email-case-duplicate", Email: "LEGACY@example.com", AffCode: "case2"}
	require.NoError(t, DB.Create(&editor).Error)
	require.NoError(t, DB.Create(&duplicate).Error)

	// An omitted email is passed through unchanged and keeps the stored casing.
	editor.DisplayName = "kept"
	require.NoError(t, editor.Edit(false))
	require.Equal(t, "Legacy@Example.com", editor.Email)

	// An explicit normalized address is stored even though another legacy
	// account shares the same normalized address.
	editor.Email, editor.DisplayName = "legacy@example.com", "lowered"
	require.NoError(t, editor.Edit(false))
	var stored User
	require.NoError(t, DB.First(&stored, editor.Id).Error)
	require.Equal(t, "legacy@example.com", stored.Email)
	require.Equal(t, "lowered", stored.DisplayName)
	var other User
	require.NoError(t, DB.First(&other, duplicate.Id).Error)
	require.Equal(t, "LEGACY@example.com", other.Email)
}

func TestUserEditEmailWaitsForConcurrentRegistration(t *testing.T) {
	useModelIntegrationTestDB(t, &User{})
	editor := User{Username: "email-edit-register", Email: "before@example.com", AffCode: "editor"}
	require.NoError(t, DB.Create(&editor).Error)

	// Hold the registration's email claim until the administrator starts the
	// edit. The edit must check availability after that transaction commits.
	tx := DB.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })
	registered := User{Username: "email-register", Email: "target@example.com"}
	require.NoError(t, registered.InsertWithTx(tx, 0, common.UserQuotaSettings{}))
	started := make(chan struct{}, 1)
	require.NoError(t, DB.Callback().Query().Before("gorm:query").Register("test:email_edit_started", func(*gorm.DB) {
		select {
		case started <- struct{}{}:
		default:
		}
	}))
	t.Cleanup(func() { _ = DB.Callback().Query().Remove("test:email_edit_started") })
	editor.Email = "target@example.com"
	result := make(chan error, 1)
	go func() { result <- editor.Edit(false) }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("email edit did not start")
	}
	// The edit's locking read must wait for the uncommitted registration.
	select {
	case err := <-result:
		t.Fatalf("email edit finished before the registration committed: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, tx.Commit().Error)
	select {
	case err := <-result:
		require.ErrorIs(t, err, ErrEmailAlreadyTaken)
	case <-time.After(10 * time.Second):
		t.Fatal("email edit did not finish after registration committed")
	}
	count, err := CountUsersByEmail("target@example.com")
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
}
