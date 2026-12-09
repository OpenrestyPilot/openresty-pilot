package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Agent-enrolled nodes publish through the Agent task channel and have no
// local Quickstart demo container behind targetForNode. Their readiness and
// observed release therefore come from the Agent heartbeat and the version
// the publish pipeline recorded on the node, not from local docker/file
// probes.

// nodePublishReady reports whether a node can be inspected or published to.
func (s *Server) nodePublishReady(ctx context.Context, node orpDocument) error {
	if _, err := targetForNode(node); err == nil {
		return demoNodeReady(ctx, node)
	}
	if !nodeHasAgent(node) {
		return errors.New("该节点尚未配置受控发布通道")
	}
	return s.agentNodeReady(ctx, node)
}

func (s *Server) agentNodeReady(ctx context.Context, node orpDocument) error {
	nodeID, err := resourceNumber(node["id"])
	if err != nil || nodeID < 1 {
		return errors.New("节点 ID 无效")
	}
	var received time.Time
	err = s.db.QueryRowContext(ctx, "SELECT received_at FROM orp_agent_heartbeat WHERE node_id=? AND received_at>DATE_SUB(NOW(6),INTERVAL 2 MINUTE)", nodeID).Scan(&received)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("Agent 心跳已过期，请确认节点 Agent 在线后重试")
	}
	return err
}

// currentNodeRelease renders the expected release for this node's own publish
// profile. Demo nodes keep their local port mapping; Agent nodes use the
// static release profile with the fixed probe port.
func (s *Server) currentNodeRelease(ctx context.Context, node orpDocument, centerID int64, releaseID string) (orpRelease, releaseSnapshot, error) {
	if _, err := targetForNode(node); err == nil {
		return s.currentCenterRelease(ctx, node, centerID, releaseID)
	}
	if !nodeHasAgent(node) {
		return orpRelease{}, releaseSnapshot{}, errors.New("该节点尚未配置受控发布通道")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return orpRelease{}, releaseSnapshot{}, err
	}
	defer tx.Rollback()
	resources, singletons, err := loadReleaseInput(tx, centerID)
	if err != nil {
		return orpRelease{}, releaseSnapshot{}, err
	}
	// 站点按节点归属裁剪：绑定到其它节点的站点不进入本节点配置。
	resources = filterReleaseResourcesForNode(resources, documentInt64(node, "id"))
	snapshot := releaseSnapshot{Resources: resources, Singletons: singletons}
	release, err := renderReleaseForTarget(centerID, releaseID, resources, singletons, agentProbePort)
	if err != nil {
		return orpRelease{}, releaseSnapshot{}, err
	}
	canonical, err := renderRelease(centerID, releaseID, resources, singletons)
	if err != nil {
		return orpRelease{}, releaseSnapshot{}, err
	}
	release.Digest = canonical.Digest
	if err := tx.Commit(); err != nil {
		return orpRelease{}, releaseSnapshot{}, err
	}
	return release, snapshot, nil
}

// observedNodeRelease returns the release the node currently serves.
func (s *Server) observedNodeRelease(ctx context.Context, node orpDocument) (string, error) {
	if _, err := targetForNode(node); err == nil {
		return observedDemoRelease(ctx, node)
	}
	if !nodeHasAgent(node) {
		return "", errors.New("该节点尚未配置受控发布通道")
	}
	if err := s.agentNodeReady(ctx, node); err != nil {
		return "", err
	}
	version := strings.TrimSpace(toString(node["activeVersion"]))
	if version == "" {
		return "", errors.New("节点尚未回报活动版本")
	}
	return version, nil
}
