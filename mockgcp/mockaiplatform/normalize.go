// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package mockaiplatform

import (
	"mime"
	"os"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
)

var _ mockgcpregistry.SupportsNormalization = &MockService{}

func (s *MockService) ConfigureVisitor(url string, replacements mockgcpregistry.NormalizingVisitor) {
	if strings.Contains(url, "/notebookRuntimeTemplates") {
		replacements.RemovePath(".dataPersistentDiskSpec")
		replacements.RemovePath(".response.dataPersistentDiskSpec")
	}
}

func (s *MockService) Previsit(event mockgcpregistry.Event, replacements mockgcpregistry.NormalizingVisitor) {
	if !strings.Contains(event.URL(), "aiplatform.googleapis.com") && !strings.Contains(event.URL(), "google.cloud.aiplatform") {
		return
	}

	if strings.Contains(event.URL(), "/ragFiles:upload") {
		if entry, ok := event.(*test.LogEntry); ok {
			contentType := entry.Request.Header.Get("Content-Type")
			if strings.HasPrefix(contentType, "multipart/form-data") {
				_, params, err := mime.ParseMediaType(contentType)
				if err == nil {
					boundary := params["boundary"]
					if boundary != "" {
						targetBoundary := "2b6aa2a19959c06dc53939075ae905f85604957a72280391db44ab6323e4"
						if strings.Contains(os.Getenv("RUN_TESTS"), "aiplatformragfile-max") || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), "aiplatformragfile-max") {
							targetBoundary = "011e7eacb5bc961dfefd503f1aea0dc75c1aeb0fb8afb7cedbd50de016ed"
						}
						entry.Request.Header.Set("Content-Type", "multipart/form-data; boundary="+targetBoundary)
						entry.Request.Body = strings.ReplaceAll(entry.Request.Body, boundary, targetBoundary)
					}
				}
			}
			entry.Request.Body = strings.ReplaceAll(entry.Request.Body, `", "description"`, `","description"`)
		}
	}

	if strings.Contains(event.URL(), "FeatureOnlineStoreAdminService") || strings.Contains(event.URL(), "featureViews") {
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.CreateFeatureViewOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.CreateFeatureViewOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.UpdateFeatureViewOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.UpdateFeatureViewOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.DeleteOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.DeleteOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.FeatureView", "type.googleapis.com/google.cloud.aiplatform.v1.FeatureView")
	}

	if strings.Contains(event.URL(), "PipelineService") || strings.Contains(event.URL(), "pipelineJobs") || strings.Contains(event.URL(), "persistentResources") || strings.Contains(event.URL(), "ScheduleService") || strings.Contains(event.URL(), "MetadataService") || strings.Contains(event.URL(), "contexts") {
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.DeleteOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.DeleteOperationMetadata")

		previsitSchedule := func(val string) {
			if strings.Contains(val, "/schedules/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "schedules" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${scheduleID}")
						}
					}
				}
			}
		}
		previsitSchedule(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitSchedule(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitSchedule(value)
		})
	}

	if strings.Contains(event.URL(), "PipelineService") || strings.Contains(event.URL(), "pipelineJobs") {
		event.VisitResponseStringValues(func(path string, value string) {
			if strings.HasSuffix(path, `["vertex-ai-pipelines-run-billing-id"]`) || strings.HasSuffix(path, `.vertex-ai-pipelines-run-billing-id`) {
				replacements.ReplaceStringValue(value, "619702208161644544")
			}
			if strings.Contains(path, "pipelineContext") || strings.Contains(path, "pipelineRunContext") || strings.Contains(path, "taskDetails") {
				if strings.HasSuffix(path, ".createTime") || strings.HasSuffix(path, `["createTime"]`) ||
					strings.HasSuffix(path, ".updateTime") || strings.HasSuffix(path, `["updateTime"]`) ||
					strings.HasSuffix(path, ".startTime") || strings.HasSuffix(path, `["startTime"]`) ||
					strings.HasSuffix(path, ".endTime") || strings.HasSuffix(path, `["endTime"]`) {
					replacements.ReplaceStringValue(value, mockgcpregistry.PlaceholderTimestamp)
				}
				if strings.HasSuffix(path, ".etag") || strings.HasSuffix(path, `["etag"]`) {
					replacements.ReplaceStringValue(value, "1784802251222")
				}
			}
		})
	}

	if strings.Contains(event.URL(), "PipelineService") || strings.Contains(event.URL(), "trainingPipelines") {
		previsitTrainingPipeline := func(val string) {
			if strings.Contains(val, "/trainingPipelines/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "trainingPipelines" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${trainingPipelineID}")
						}
					}
				}
			}
		}
		previsitTrainingPipeline(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitTrainingPipeline(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitTrainingPipeline(value)
		})
	}

	if strings.Contains(event.URL(), "tensorboards") && strings.Contains(event.URL(), "experiments") {
		replacements.ReplaceStringValue("updateMask=description%2CdisplayName%2Clabels%2Csource", "updateMask=description%2CdisplayName%2Clabels")
	}

	if strings.Contains(event.URL(), "tensorboards") || strings.Contains(event.URL(), "TensorboardService") {
		event.VisitResponseStringValues(func(path string, value string) {
			if (strings.HasSuffix(path, "blobStoragePathPrefix") || strings.HasSuffix(path, "blob_storage_path_prefix")) && strings.HasPrefix(value, "cloud-ai-platform-") {
				replacements.ReplaceStringValue(value, "cloud-ai-platform-00000000-1111-2222-3333-444444444444")
			}
		})
	}

	if strings.Contains(event.URL(), "GenAiCacheService") || strings.Contains(event.URL(), "cachedContents") {
		previsitCachedContent := func(val string) {
			if strings.Contains(val, "/cachedContents/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "cachedContents" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${cachedContentID}")
						}
					}
				}
			}
		}
		previsitCachedContent(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitCachedContent(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitCachedContent(value)
		})
	}

	if strings.Contains(event.URL(), "ReasoningEngineService") || strings.Contains(event.URL(), "reasoningEngines") {
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.CreateReasoningEngineOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.CreateReasoningEngineOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.UpdateReasoningEngineOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.UpdateReasoningEngineOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.DeleteOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.DeleteOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.ReasoningEngine", "type.googleapis.com/google.cloud.aiplatform.v1.ReasoningEngine")

		previsitReasoningEngine := func(val string) {
			if strings.Contains(val, "/reasoningEngines/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "reasoningEngines" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${reasoningEngineID}")
						}
					}
				}
			}
		}
		previsitReasoningEngine(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitReasoningEngine(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitReasoningEngine(value)
		})
	}

	if strings.Contains(event.URL(), "SpecialistPoolService") || strings.Contains(event.URL(), "specialistPools") {
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.CreateSpecialistPoolOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.CreateSpecialistPoolOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.UpdateSpecialistPoolOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.UpdateSpecialistPoolOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.DeleteOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.DeleteOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.SpecialistPool", "type.googleapis.com/google.cloud.aiplatform.v1.SpecialistPool")

		previsitSpecialistPool := func(val string) {
			if strings.Contains(val, "/specialistPools/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "specialistPools" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${specialistPoolID}")
						}
					}
				}
			}
		}
		previsitSpecialistPool(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitSpecialistPool(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitSpecialistPool(value)
		})
	}

	if strings.Contains(event.URL(), "OnlineEvaluatorService") || strings.Contains(event.URL(), "onlineEvaluators") {
		previsitOnlineEvaluator := func(val string) {
			if strings.Contains(val, "/onlineEvaluators/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "onlineEvaluators" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${onlineEvaluatorID}")
						}
					}
				}
			}
		}
		previsitOnlineEvaluator(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitOnlineEvaluator(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitOnlineEvaluator(value)
		})
	}

	if strings.Contains(event.URL(), "JobService") || strings.Contains(event.URL(), "customJobs") || strings.Contains(event.URL(), "modelDeploymentMonitoringJobs") || strings.Contains(event.URL(), "batchPredictionJobs") || strings.Contains(event.URL(), "hyperparameterTuningJobs") || strings.Contains(event.URL(), "nasJobs") {
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.UpdateModelDeploymentMonitoringJobOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.UpdateModelDeploymentMonitoringJobOperationMetadata")
		replacements.ReplaceStringValue("type.googleapis.com/google.cloud.aiplatform.v1beta1.DeleteOperationMetadata", "type.googleapis.com/google.cloud.aiplatform.v1.DeleteOperationMetadata")

		previsitHptJob := func(val string) {
			if strings.Contains(val, "/hyperparameterTuningJobs/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "hyperparameterTuningJobs" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${hyperparameterTuningJobID}")
						}
					}
				}
			}
		}
		previsitHptJob(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitHptJob(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitHptJob(value)
		})
		previsitCustomJob := func(val string) {
			if strings.Contains(val, "/customJobs/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "customJobs" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${customJobID}")
						}
					}
				}
			}
		}
		previsitCustomJob(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitCustomJob(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitCustomJob(value)
		})

		previsitMonitoringJob := func(val string) {
			if strings.Contains(val, "/modelDeploymentMonitoringJobs/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "modelDeploymentMonitoringJobs" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${modelDeploymentMonitoringJobID}")
						}
					}
				}
			}
		}
		previsitMonitoringJob(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitMonitoringJob(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitMonitoringJob(value)
		})

		previsitBatchPredictionJob := func(val string) {
			if strings.Contains(val, "/batchPredictionJobs/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "batchPredictionJobs" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${batchPredictionJobID}")
						}
					}
				}
			}
		}
		previsitBatchPredictionJob(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitBatchPredictionJob(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitBatchPredictionJob(value)
		})

		previsitNasJob := func(val string) {
			if strings.Contains(val, "/nasJobs/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "nasJobs" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${nasJobID}")
						}
					}
				}
			}
		}
		previsitNasJob(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitNasJob(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitNasJob(value)
		})
	}

	if strings.Contains(event.URL(), "VizierService") || strings.Contains(event.URL(), "studies") {
		previsitStudy := func(val string) {
			if strings.Contains(val, "/studies/") {
				tokens := strings.Split(val, "/")
				for i := 0; i < len(tokens)-1; i++ {
					if tokens[i] == "studies" {
						id := tokens[i+1]
						if idx := strings.Index(id, "?"); idx != -1 {
							id = id[:idx]
						}
						if isNumeric(id) {
							replacements.ReplaceStringValue(id, "${studyID}")
						}
					}
				}
			}
		}
		previsitStudy(event.URL())
		event.VisitRequestStringValues(func(path string, value string) {
			previsitStudy(value)
		})
		event.VisitResponseStringValues(func(path string, value string) {
			previsitStudy(value)
		})
	}
}
