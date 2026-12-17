// Package replenishment 负责二级库物资的安全库存（最低库存）策略。
// 低库存只用于仓库自身的库存预警，不再生成申购计划或读取申购数据。
package replenishment

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/material"
)

// SetPolicy 对应 set_policy：首次保存新建安全库存策略，之后按 version 乐观锁更新。
func SetPolicy(s *db.Session, stock *material.Stock, data schema.ReplenishmentPolicyWrite) (*material.Stock, error) {
	if err := common.ValidateQuantityPrecision(data.MinimumQty); err != nil {
		return nil, err
	}
	now := common.UTCNow()
	if stock.Policy == nil {
		p := &model.StockReplenishmentPolicy{StockMaterialID: stock.ID, MinimumQty: data.MinimumQty, Enabled: data.Enabled, CreatedAt: now, UpdatedAt: now, Version: 1}
		if _, err := s.Exec("INSERT INTO stock_replenishment_policy (stock_material_id, minimum_qty, enabled, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?)",
			p.StockMaterialID, p.MinimumQty, p.Enabled, p.CreatedAt, p.UpdatedAt, p.Version); err != nil {
			return nil, err
		}
		stock.Policy = p
		return stock, nil
	}
	p := stock.Policy
	if err := apperr.ValidateVersion(data.Version, p.Version); err != nil {
		return nil, err
	}
	prevVersion := p.Version
	p.MinimumQty = data.MinimumQty
	p.Enabled = data.Enabled
	p.Version++
	p.UpdatedAt = now
	if data.Version != nil {
		res, err := s.Exec("UPDATE stock_replenishment_policy SET minimum_qty = ?, enabled = ?, version = ?, updated_at = ? WHERE stock_material_id = ? AND version = ?",
			p.MinimumQty, p.Enabled, p.Version, p.UpdatedAt, p.StockMaterialID, prevVersion)
		if err != nil {
			return nil, err
		}
		if err := common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM stock_replenishment_policy WHERE stock_material_id = ?", p.StockMaterialID); err != nil {
			return nil, err
		}
		return stock, nil
	}
	if _, err := s.Exec("UPDATE stock_replenishment_policy SET minimum_qty = ?, enabled = ?, version = ?, updated_at = ? WHERE stock_material_id = ?",
		p.MinimumQty, p.Enabled, p.Version, p.UpdatedAt, p.StockMaterialID); err != nil {
		return nil, err
	}
	return stock, nil
}
