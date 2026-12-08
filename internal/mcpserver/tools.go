package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/KurobaneShin/akashi/internal/claims"
	"github.com/KurobaneShin/akashi/internal/config"
	"github.com/KurobaneShin/akashi/internal/project"
)

const rememberDescription = `Store one claim about this repository for later sessions.
akashi anchors it to the files this session read; a later recall serves it as valid only while those files are unchanged.
claim_kind: "local" (a fact about code you read), "absence" (nothing else does X), "finding" (a bug with a repro), "hypothesis" (a guess).`

const recallDescription = `Search claims stored for this repository. Each claim is checked against the files it rests on at the moment you call this.
Claims whose files changed are withheld; claims that cannot be checked are labeled. Treat every result as a lead to verify, not as an answer.`

type citationArgs struct {
	Path      string `json:"path" jsonschema:"file the claim rests on, absolute or relative to the working directory"`
	StartLine int    `json:"start_line" jsonschema:"first line, 1-based"`
	EndLine   int    `json:"end_line" jsonschema:"last line, inclusive"`
}

type rememberArgs struct {
	ClaimKind  string         `json:"claim_kind" jsonschema:"local, absence, finding or hypothesis"`
	Text       string         `json:"text" jsonschema:"the claim in one or two sentences"`
	Citations  []citationArgs `json:"citations,omitempty" jsonschema:"line ranges of files you read that support the claim"`
	TrustLevel int            `json:"trust_level,omitempty" jsonschema:"omit it: agents write only level 3"`
}

type recallArgs struct {
	Query string `json:"query" jsonschema:"words to search for"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum claims to serve, default 5, at most 20"`
}

func (s *Server) remember(ctx context.Context, req *mcp.CallToolRequest, args rememberArgs) (*mcp.CallToolResult, any, error) {
	if err := s.syncSpool(ctx); err != nil {
		return nil, nil, err
	}
	citations := make([]claims.Citation, len(args.Citations))
	for i, c := range args.Citations {
		citations[i] = claims.Citation{Path: c.Path, StartLine: c.StartLine, EndLine: c.EndLine}
	}
	claim, err := s.Store.Remember(ctx, claims.RememberInput{
		ToolUseID: toolUseID(req), Kind: claims.Kind(args.ClaimKind), Text: args.Text,
		Citations: citations, TrustLevel: args.TrustLevel,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("remember: %w", err)
	}
	return text(claims.FormatRemembered(claim)), nil, nil
}

func (s *Server) recall(ctx context.Context, req *mcp.CallToolRequest, args recallArgs) (*mcp.CallToolResult, any, error) {
	ref, cwd, err := s.caller(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	repo := project.Resolve(ctx, cwd)
	in := claims.RecallInput{SessionID: ref.SessionID, Project: repo.ID, Root: repo.Root, Query: args.Query, Limit: args.Limit}
	checked, err := s.Store.Recall(ctx, in)
	if err != nil {
		return nil, nil, fmt.Errorf("recall: %w", err)
	}
	if err := s.Store.LogRecall(ctx, claims.RecallLog{Mode: string(s.Mode), Input: in, Checked: checked}); err != nil {
		return nil, nil, fmt.Errorf("recall: %w", err)
	}
	if s.Mode != config.Serve {
		return text(claims.FormatShadow()), nil, nil
	}
	if ref.SessionID != "" {
		if err := s.Store.RecordServed(ctx, ref, checked); err != nil {
			return nil, nil, fmt.Errorf("recall: %w", err)
		}
	}
	return text(claims.FormatRecall(args.Query, checked)), nil, nil
}

func (s *Server) caller(ctx context.Context, req *mcp.CallToolRequest) (claims.CallRef, string, error) {
	id := toolUseID(req)
	if id == "" {
		return claims.CallRef{}, s.Cwd, nil
	}
	if err := s.syncSpool(ctx); err != nil {
		return claims.CallRef{}, "", err
	}
	found, err := s.Store.Caller(ctx, id)
	if err != nil {
		return claims.CallRef{}, "", fmt.Errorf("identify the calling session: %w", err)
	}
	return claims.CallRef{SessionID: found.SessionID, ToolUseID: id}, found.Cwd, nil
}
