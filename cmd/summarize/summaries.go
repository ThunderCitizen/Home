package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"thundercitizen/internal/council"
	"thundercitizen/internal/database"
)

const summaryFile = "static/councillors/summaries.json"

type summaryExportWithMeta struct {
	ExportedAt string                         `json:"exported_at"`
	Motions    []motionSummaryRecord          `json:"motions"`
	Meetings   []meetingSummaryRecordWithDate `json:"meetings"`
}

type motionSummaryRecord struct {
	MeetingID   string `json:"meeting_id"`
	MeetingDate string `json:"meeting_date"`
	AgendaItem  string `json:"agenda_item"`
	LLMSummary  string `json:"llm_summary"`
	LLMLabel    string `json:"llm_label"`
	LLMModel    string `json:"llm_model"`
	MediaURL    string `json:"media_url"`
}

type meetingSummaryRecordWithDate struct {
	MeetingID  string `json:"meeting_id"`
	Date       string `json:"date"`
	LLMSummary string `json:"llm_summary"`
	LLMModel   string `json:"llm_model"`
}

func resolveDBURL(dbURL string) string {
	if dbURL != "" {
		return dbURL
	}
	return database.DefaultURL()
}

func exportSummaries(dbURL string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	pool, err := database.Connect(ctx, resolveDBURL(dbURL))
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT mo.meeting_id, m.date::text, mo.agenda_item,
		       COALESCE(mo.llm_summary, ''), COALESCE(mo.llm_label, ''),
		       COALESCE(mo.llm_model, ''), COALESCE(mo.media_url, '')
		FROM council_motions mo
		JOIN council_meetings m ON m.id = mo.meeting_id
		WHERE mo.llm_summary != '' OR mo.media_url IS NOT NULL
		ORDER BY m.date, mo.agenda_item`)
	if err != nil {
		return fmt.Errorf("querying motions: %w", err)
	}
	defer rows.Close()

	var motions []motionSummaryRecord
	for rows.Next() {
		var r motionSummaryRecord
		if err := rows.Scan(&r.MeetingID, &r.MeetingDate, &r.AgendaItem,
			&r.LLMSummary, &r.LLMLabel, &r.LLMModel, &r.MediaURL); err != nil {
			return fmt.Errorf("scanning motion: %w", err)
		}
		motions = append(motions, r)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterating motions: %w", err)
	}

	mRows, err := pool.Query(ctx, `
		SELECT id, date::text, COALESCE(llm_summary, ''), COALESCE(llm_model, '')
		FROM council_meetings
		WHERE llm_summary != ''
		ORDER BY date`)
	if err != nil {
		return fmt.Errorf("querying meetings: %w", err)
	}
	defer mRows.Close()

	var meetings []meetingSummaryRecordWithDate
	for mRows.Next() {
		var r meetingSummaryRecordWithDate
		if err := mRows.Scan(&r.MeetingID, &r.Date, &r.LLMSummary, &r.LLMModel); err != nil {
			return fmt.Errorf("scanning meeting: %w", err)
		}
		meetings = append(meetings, r)
	}
	if err := mRows.Err(); err != nil {
		return fmt.Errorf("iterating meetings: %w", err)
	}

	export := summaryExportWithMeta{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Motions:    motions,
		Meetings:   meetings,
	}

	out, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling: %w", err)
	}

	if err := os.WriteFile(summaryFile, out, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", summaryFile, err)
	}

	fmt.Printf("Exported %d motion summaries, %d meeting summaries to %s\n",
		len(motions), len(meetings), summaryFile)
	return nil
}

func importSummaries(dbURL string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	pool, err := database.Connect(ctx, resolveDBURL(dbURL))
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	return council.ImportSummariesFromFile(ctx, pool, summaryFile)
}
