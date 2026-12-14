// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package cloudfunctions2

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestStorageSourceMapFromResourceData(t *testing.T) {
	t.Parallel()

	testSchema := map[string]*schema.Schema{
		"build_config": {
			Type:     schema.TypeList,
			Optional: true,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"source": {
						Type:     schema.TypeList,
						Optional: true,
						Elem: &schema.Resource{
							Schema: map[string]*schema.Schema{
								"storage_source": {
									Type:     schema.TypeList,
									Optional: true,
									Elem: &schema.Resource{
										Schema: map[string]*schema.Schema{
											"bucket": {
												Type:     schema.TypeString,
												Optional: true,
											},
											"object": {
												Type:     schema.TypeString,
												Optional: true,
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	t.Run("nil ResourceData", func(t *testing.T) {
		res := getStorageSourceMapFromResourceData(nil)
		if res != nil {
			t.Fatalf("expected nil, got %v", res)
		}
	})

	t.Run("empty ResourceData", func(t *testing.T) {
		d := schema.TestResourceDataRaw(t, testSchema, map[string]interface{}{})
		res := getStorageSourceMapFromResourceData(d)
		if res != nil {
			t.Fatalf("expected nil, got %v", res)
		}
		bRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceBucket("fallback-v", d, nil)
		if bRes != "fallback-v" {
			t.Fatalf("expected 'fallback-v', got %v", bRes)
		}
		oRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceObject("fallback-v", d, nil)
		if oRes != "fallback-v" {
			t.Fatalf("expected 'fallback-v', got %v", oRes)
		}
	})

	t.Run("populated valid strings in storage_source", func(t *testing.T) {
		raw := map[string]interface{}{
			"build_config": []interface{}{
				map[string]interface{}{
					"source": []interface{}{
						map[string]interface{}{
							"storage_source": []interface{}{
								map[string]interface{}{
									"bucket": "my-bucket",
									"object": "my-object",
								},
							},
						},
					},
				},
			},
		}
		d := schema.TestResourceDataRaw(t, testSchema, raw)
		res := getStorageSourceMapFromResourceData(d)
		if res == nil {
			t.Fatal("expected non-nil map, got nil")
		}
		if res["bucket"] != "my-bucket" {
			t.Fatalf("expected bucket 'my-bucket', got %v", res["bucket"])
		}
		if res["object"] != "my-object" {
			t.Fatalf("expected object 'my-object', got %v", res["object"])
		}

		bRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceBucket("api-bucket", d, nil)
		if bRes != "my-bucket" {
			t.Fatalf("expected flatten bucket to return 'my-bucket', got %v", bRes)
		}
		oRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceObject("api-object", d, nil)
		if oRes != "my-object" {
			t.Fatalf("expected flatten object to return 'my-object', got %v", oRes)
		}
	})

	t.Run("fallback when flat GetOk fails but nested build_config exists", func(t *testing.T) {
		// Schema where storage_source is a TypeList of TypeMap so that flat GetOk fails
		// for 'bucket' and 'object', triggering the fallback getStorageSourceMapFromResourceData path.
		fallbackSchema := map[string]*schema.Schema{
			"build_config": {
				Type:     schema.TypeList,
				Optional: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"source": {
							Type:     schema.TypeList,
							Optional: true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"storage_source": {
										Type:     schema.TypeList,
										Optional: true,
										Elem: &schema.Schema{
											Type: schema.TypeMap,
										},
									},
								},
							},
						},
					},
				},
			},
		}

		t.Run("valid bucket and object in fallback", func(t *testing.T) {
			raw := map[string]interface{}{
				"build_config": []interface{}{
					map[string]interface{}{
						"source": []interface{}{
							map[string]interface{}{
								"storage_source": []interface{}{
									map[string]interface{}{
										"bucket": "fallback-bucket",
										"object": "fallback-object",
									},
								},
							},
						},
					},
				},
			}
			d := schema.TestResourceDataRaw(t, fallbackSchema, raw)

			bRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceBucket("api-bucket", d, nil)
			if bRes != "fallback-bucket" {
				t.Fatalf("expected 'fallback-bucket', got %v", bRes)
			}
			oRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceObject("api-object", d, nil)
			if oRes != "fallback-object" {
				t.Fatalf("expected 'fallback-object', got %v", oRes)
			}
		})

		t.Run("nil or non-string values do not panic and return fallback v", func(t *testing.T) {
			raw := map[string]interface{}{
				"build_config": []interface{}{
					map[string]interface{}{
						"source": []interface{}{
							map[string]interface{}{
								"storage_source": []interface{}{
									map[string]interface{}{
										"bucket": "",
										"object": "",
									},
								},
							},
						},
					},
				},
			}
			d := schema.TestResourceDataRaw(t, fallbackSchema, raw)
			// Explicitly set non-string / nil in the raw data map of build_config to test comma-ok safety
			if bc, ok := d.GetOk("build_config"); ok {
				if bcList, ok := bc.([]interface{}); ok && len(bcList) > 0 {
					if bcMap, ok := bcList[0].(map[string]interface{}); ok {
						if src, ok := bcMap["source"].([]interface{}); ok && len(src) > 0 {
							if srcMap, ok := src[0].(map[string]interface{}); ok {
								if ss, ok := srcMap["storage_source"].([]interface{}); ok && len(ss) > 0 {
									if ssMap, ok := ss[0].(map[string]interface{}); ok {
										ssMap["bucket"] = 12345 // non-string int
										ssMap["object"] = nil   // nil value
									}
								}
							}
						}
					}
				}
			}

			// Should safely fall back to api value without panic
			bRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceBucket("api-bucket", d, nil)
			if bRes != "api-bucket" {
				t.Fatalf("expected 'api-bucket', got %v", bRes)
			}
			oRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceObject("api-object", d, nil)
			if oRes != "api-object" {
				t.Fatalf("expected 'api-object', got %v", oRes)
			}
		})

		t.Run("empty string values return fallback v", func(t *testing.T) {
			raw := map[string]interface{}{
				"build_config": []interface{}{
					map[string]interface{}{
						"source": []interface{}{
							map[string]interface{}{
								"storage_source": []interface{}{
									map[string]interface{}{
										"bucket": "",
										"object": "",
									},
								},
							},
						},
					},
				},
			}
			d := schema.TestResourceDataRaw(t, fallbackSchema, raw)

			bRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceBucket("api-bucket", d, nil)
			if bRes != "api-bucket" {
				t.Fatalf("expected 'api-bucket', got %v", bRes)
			}
			oRes := flattenCloudfunctions2functionBuildConfigSourceStorageSourceObject("api-object", d, nil)
			if oRes != "api-object" {
				t.Fatalf("expected 'api-object', got %v", oRes)
			}
		})
	})
}
