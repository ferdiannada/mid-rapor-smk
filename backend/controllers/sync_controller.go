package controllers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/services"
)

type SyncController struct{}

func NewSyncController() *SyncController {
	return &SyncController{}
}

func (ctrl *SyncController) SyncDapodik(c *gin.Context) {
	opts := services.SyncOptions{
		SyncGtk:                 true,
		SyncRombel:              true,
		SyncSiswa:               true,
		SyncPembelajaran:        true,
		DryRun:                  false,
		PreserveManualOverrides: true,
		PurgeMock:               false,
	}
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&opts); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{
				"status":  "error",
				"message": "Format opsi sinkronisasi Dapodik tidak valid: " + err.Error(),
			})
			return
		}
	}

	userID, _ := c.Get("user_id")
	userIDStr, _ := userID.(string)

	dapodikSvc := services.NewDapodikService()

	// Synchronous fallback only when explicitly requested via ?mode=sync
	if c.Query("mode") == "sync" {
		summary, err := dapodikSvc.SyncDataWithOptions(opts, userIDStr)
		if err != nil {
			if errors.Is(err, services.ErrSyncAlreadyInProgress) {
				c.JSON(http.StatusConflict, gin.H{
					"status":  "error",
					"message": err.Error(),
				})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{
				"status":  "error",
				"message": err.Error(),
			})
			return
		}
		c.JSON(http.StatusOK, summary)
		return
	}

	job, err := dapodikSvc.StartAsyncSync(opts, userIDStr)
	if err != nil {
		if errors.Is(err, services.ErrSyncAlreadyInProgress) {
			latestJob, _ := services.GetDapodikSyncStatus("")
			c.JSON(http.StatusConflict, gin.H{
				"status":  "error",
				"message": err.Error(),
				"job":     latestJob,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"status":  "accepted",
		"message": "Sinkronisasi Dapodik dimulai di latar belakang",
		"job_id":  job.JobID,
		"job":     job,
	})
}

func (ctrl *SyncController) GetSyncStatus(c *gin.Context) {
	jobID := c.Query("job_id")
	job, found := services.GetDapodikSyncStatus(jobID)
	if jobID != "" && !found {
		c.JSON(http.StatusNotFound, gin.H{
			"status":  "error",
			"message": "Status sinkronisasi Dapodik tidak ditemukan atau sudah kedaluwarsa",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"job":    job,
	})
}
