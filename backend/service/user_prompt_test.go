package service

import (
	"strings"
	"testing"
)

func TestUpdateProfilePrompt(t *testing.T) {
	db := setupCoverageDB(t)
	userID := seedCoverageUser(t, db, "prompt@example.com", "")

	// set a prompt
	set := "avoid high-impact jumps"
	updated, err := UpdateProfile(userID, UpdateProfileParams{Prompt: &set})
	if err != nil || updated.Prompt != set {
		t.Fatalf("UpdateProfile set prompt = %+v, %v", updated, err)
	}

	// exactly 500 characters is accepted
	exact := strings.Repeat("x", MaxProfilePromptLength)
	updated, err = UpdateProfile(userID, UpdateProfileParams{Prompt: &exact})
	if err != nil || updated.Prompt != exact {
		t.Fatalf("UpdateProfile 500-char prompt = %+v, %v", updated, err)
	}

	// over 500 characters is rejected and the stored value is unchanged
	long := strings.Repeat("x", MaxProfilePromptLength+1)
	if _, err := UpdateProfile(userID, UpdateProfileParams{Prompt: &long}); err == nil {
		t.Fatal("over-long prompt must fail")
	}
	unchanged, err := UpdateProfile(userID, UpdateProfileParams{})
	if err != nil || unchanged.Prompt != exact {
		t.Fatalf("failed update must leave the prompt unchanged = %+v, %v", unchanged, err)
	}

	// a nil prompt leaves the stored value untouched
	same, err := UpdateProfile(userID, UpdateProfileParams{})
	if err != nil || same.Prompt != exact {
		t.Fatalf("UpdateProfile nil prompt = %+v, %v", same, err)
	}

	// an empty prompt clears the stored value
	empty := ""
	cleared, err := UpdateProfile(userID, UpdateProfileParams{Prompt: &empty})
	if err != nil || cleared.Prompt != "" {
		t.Fatalf("UpdateProfile empty prompt = %+v, %v", cleared, err)
	}
}
