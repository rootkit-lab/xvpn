package store

import "gorm.io/gorm"

// DeleteIssue apaga uma issue e seus registos dependentes numa transação
// (hard-delete, irreversível). Remove: attachments, cartões de board (WorkItem),
// thread + mensagens/comentários + membros + receipts, e desassocia sub-issues.
//
// Não remove os blobs de anexo em disco (XVPN_ISSUE_ATTACHMENTS_DIR) — o chamador
// pode limpá-los separadamente se necessário.
func DeleteIssue(db *gorm.DB, projectID uint, issue *Issue) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// Anexos da issue.
		if err := tx.Where("project_id = ? AND issue_number = ?", projectID, issue.Number).
			Delete(&IssueAttachment{}).Error; err != nil {
			return err
		}

		// Cartões de board (WorkItem) que apontam para esta issue, nos work-projects deste projeto.
		var wpIDs []uint
		if err := tx.Model(&WorkProject{}).Where("project_id = ?", projectID).
			Pluck("id", &wpIDs).Error; err != nil {
			return err
		}
		if len(wpIDs) > 0 {
			if err := tx.Where("issue_number = ? AND work_project_id IN ?", issue.Number, wpIDs).
				Delete(&WorkItem{}).Error; err != nil {
				return err
			}
		}

		// Thread da issue: comentários (Message), receipts, membros e o próprio DirectThread.
		if issue.ThreadID != 0 {
			var msgIDs []uint
			if err := tx.Model(&Message{}).
				Where("thread_kind = ? AND thread_id = ?", ThreadKindDM, issue.ThreadID).
				Pluck("id", &msgIDs).Error; err != nil {
				return err
			}
			if len(msgIDs) > 0 {
				if err := tx.Where("message_id IN ?", msgIDs).Delete(&MessageReceipt{}).Error; err != nil {
					return err
				}
			}
			if err := tx.Where("thread_kind = ? AND thread_id = ?", ThreadKindDM, issue.ThreadID).
				Delete(&Message{}).Error; err != nil {
				return err
			}
			if err := tx.Where("thread_id = ?", issue.ThreadID).Delete(&DirectThreadMember{}).Error; err != nil {
				return err
			}
			if err := tx.Where("id = ?", issue.ThreadID).Delete(&DirectThread{}).Error; err != nil {
				return err
			}
		}

		// Desassocia sub-issues (filhas) para não deixá-las com pai inexistente.
		if err := tx.Model(&Issue{}).
			Where("project_id = ? AND parent_issue_number = ?", projectID, issue.Number).
			Update("parent_issue_number", nil).Error; err != nil {
			return err
		}

		// A issue.
		return tx.Where("id = ?", issue.ID).Delete(&Issue{}).Error
	})
}
