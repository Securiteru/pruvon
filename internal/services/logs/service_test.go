package logs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pruvon/pruvon/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchLogs_MissingFileReturnsEmpty(t *testing.T) {
	tempDir := t.TempDir()
	logFile := filepath.Join(tempDir, "nested", "activity.log")
	prev := activityLogPath()
	SetActivityLogPath(logFile)
	t.Cleanup(func() { SetActivityLogPath(prev) })

	result, err := SearchLogs(models.LogSearchParams{Page: 1, PerPage: 20})
	require.NoError(t, err)
	assert.Equal(t, 1, result.Page)
	assert.Equal(t, 1, result.TotalPages)
	assert.Equal(t, 0, result.TotalLogs)
	assert.Empty(t, result.Logs)
}

func TestSearchLogs_ReadsEntries(t *testing.T) {
	tempDir := t.TempDir()
	logFile := filepath.Join(tempDir, "activity.log")
	prev := activityLogPath()
	SetActivityLogPath(logFile)
	t.Cleanup(func() { SetActivityLogPath(prev) })

	testTime1, _ := time.Parse(time.RFC3339, "2023-01-01T10:00:00Z")
	testTime2, _ := time.Parse(time.RFC3339, "2023-01-01T11:00:00Z")
	testLogs := []models.ActivityLog{
		{
			Time:       testTime1,
			RequestID:  "req1",
			IP:         "127.0.0.1",
			User:       "testuser",
			AuthType:   "user",
			Action:     "login",
			Method:     "POST",
			Route:      "/api/login",
			Parameters: []byte("{}"),
			StatusCode: 200,
		},
		{
			Time:       testTime2,
			RequestID:  "req2",
			IP:         "127.0.0.1",
			User:       "testuser",
			AuthType:   "user",
			Action:     "app_create",
			Method:     "POST",
			Route:      "/api/apps",
			Parameters: []byte(`{"name":"testapp"}`),
			StatusCode: 201,
		},
	}

	file, err := os.Create(logFile)
	require.NoError(t, err)
	for _, log := range testLogs {
		logJSON, err := json.Marshal(log)
		require.NoError(t, err)
		_, err = file.Write(append(logJSON, '\n'))
		require.NoError(t, err)
	}
	require.NoError(t, file.Close())

	result, err := SearchLogs(models.LogSearchParams{Page: 1, PerPage: 20})
	require.NoError(t, err)
	assert.Equal(t, 2, result.TotalLogs)
	require.Len(t, result.Logs, 2)
	assert.Equal(t, "app_create", result.Logs[0].Action)
	assert.Equal(t, "login", result.Logs[1].Action)
}

func TestLogActivity_CreatesParentDir(t *testing.T) {
	tempDir := t.TempDir()
	logFile := filepath.Join(tempDir, "pruvon", "activity.log")
	prev := activityLogPath()
	SetActivityLogPath(logFile)
	t.Cleanup(func() { SetActivityLogPath(prev) })

	err := LogActivity(models.ActivityLog{
		Time:      time.Now(),
		RequestID: "req-create-dir",
		User:      "tester",
		Action:    "test_write",
		Method:    "GET",
		Route:     "/api/logs",
	})
	require.NoError(t, err)

	info, err := os.Stat(logFile)
	require.NoError(t, err)
	assert.False(t, info.IsDir())
	assert.Greater(t, info.Size(), int64(0))
}

func TestGetLogTail(t *testing.T) {
	// Create a temporary log file
	tempDir := t.TempDir()
	logFile := filepath.Join(tempDir, "test.log")

	// Create test content
	testLines := []string{
		"line 1",
		"line 2",
		"line 3",
		"line 4",
		"line 5",
	}

	file, err := os.Create(logFile)
	require.NoError(t, err)
	defer file.Close()

	for _, line := range testLines {
		_, err = file.WriteString(line + "\n")
		require.NoError(t, err)
	}

	// Test getting last 3 lines
	lines, err := GetLogTail(logFile, 3)
	assert.NoError(t, err)
	assert.Len(t, lines, 3)
	assert.Equal(t, "line 3", lines[0])
	assert.Equal(t, "line 4", lines[1])
	assert.Equal(t, "line 5", lines[2])

	// Test getting more lines than available
	lines, err = GetLogTail(logFile, 10)
	assert.NoError(t, err)
	assert.Len(t, lines, 5)

	// Test with zero lines
	lines, err = GetLogTail(logFile, 0)
	assert.NoError(t, err)
	assert.Len(t, lines, 0)

	// Test with non-existent file
	lines, err = GetLogTail("/non/existent/file.log", 5)
	assert.NoError(t, err) // Should return empty slice for non-existent file
	assert.Len(t, lines, 0)
}
