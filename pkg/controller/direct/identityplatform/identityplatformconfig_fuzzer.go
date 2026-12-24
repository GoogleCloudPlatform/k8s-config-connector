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

// +tool:fuzz-gen
// proto.message: google.cloud.identitytoolkit.v2.Config
// api.group: identityplatform.cnrm.cloud.google.com

package identityplatform

import (
	api "google.golang.org/api/identitytoolkit/v2"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(identityPlatformConfigFuzzer())
}

func identityPlatformConfigFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&api.GoogleCloudIdentitytoolkitAdminV2Config{},
		IdentityPlatformConfigSpec_FromAPI, IdentityPlatformConfigSpec_ToAPI,
		IdentityPlatformConfigStatus_FromAPI, IdentityPlatformConfigStatus_ToAPI,
	)

	// Field Comparison & Mapping Status:
	//
	// KRM Spec Fields:
	// - authorizedDomains maps to .AuthorizedDomains
	// - blockingFunctions.triggers maps to .BlockingFunctions.Triggers
	// - client.permissions.disabledUserDeletion maps to .Client.Permissions.DisabledUserDeletion
	// - client.permissions.disabledUserSignup maps to .Client.Permissions.DisabledUserSignup
	// - mfa.state maps to .Mfa.State
	// - monitoring.requestLogging.enabled maps to .Monitoring.RequestLogging.Enabled
	// - multiTenant.allowTenants maps to .MultiTenant.AllowTenants
	// - multiTenant.defaultTenantLocationRef maps to .MultiTenant.DefaultTenantLocation
	// - notification.defaultLocale maps to .Notification.DefaultLocale
	// - notification.sendEmail.callbackUri maps to .Notification.SendEmail.CallbackUri
	// - notification.sendEmail.changeEmailTemplate (body, bodyFormat, replyTo, senderDisplayName, senderLocalPart, subject)
	//     maps to .Notification.SendEmail.ChangeEmailTemplate
	// - notification.sendEmail.dnsInfo.useCustomDomain maps to .Notification.SendEmail.DnsInfo.UseCustomDomain
	// - notification.sendEmail.method maps to .Notification.SendEmail.Method
	// - notification.sendEmail.resetPasswordTemplate (body, bodyFormat, replyTo, senderDisplayName, senderLocalPart, subject)
	//     maps to .Notification.SendEmail.ResetPasswordTemplate
	// - notification.sendEmail.revertSecondFactorAdditionTemplate (body, bodyFormat, replyTo, senderDisplayName, senderLocalPart, subject)
	//     maps to .Notification.SendEmail.RevertSecondFactorAdditionTemplate
	// - notification.sendEmail.smtp (host, password, port, securityMode, senderEmail, username)
	//     maps to .Notification.SendEmail.Smtp
	// - notification.sendEmail.verifyEmailTemplate (body, bodyFormat, replyTo, senderDisplayName, senderLocalPart, subject)
	//     maps to .Notification.SendEmail.VerifyEmailTemplate
	// - notification.sendSms.useDeviceLocale maps to .Notification.SendSms.UseDeviceLocale
	// - projectRef: standard KCC resource identity / parent reference (not an API field)
	// - quota.signUpQuotaConfig (quota, quotaDuration, startTime) maps to .Quota.SignUpQuotaConfig
	// - signIn.allowDuplicateEmails maps to .SignIn.AllowDuplicateEmails
	// - signIn.anonymous.enabled maps to .SignIn.Anonymous.Enabled
	// - signIn.email.enabled maps to .SignIn.Email.Enabled
	// - signIn.email.passwordRequired maps to .SignIn.Email.PasswordRequired
	// - signIn.phoneNumber.enabled maps to .SignIn.PhoneNumber.Enabled
	// - signIn.phoneNumber.testPhoneNumbers maps to .SignIn.PhoneNumber.TestPhoneNumbers
	//
	// KRM Status Fields:
	// - client.apiKey maps to .Client.ApiKey
	// - client.firebaseSubdomain maps to .Client.FirebaseSubdomain
	// - conditions: standard KCC status condition list (not an API field)
	// - externalRef: standard KCC externalRef (not an API field)
	// - notification.sendEmail.changeEmailTemplate.customized maps to .Notification.SendEmail.ChangeEmailTemplate.Customized
	// - notification.sendEmail.dnsInfo.customDomain maps to .Notification.SendEmail.DnsInfo.CustomDomain
	// - notification.sendEmail.dnsInfo.customDomainState maps to .Notification.SendEmail.DnsInfo.CustomDomainState
	// - notification.sendEmail.dnsInfo.domainVerificationRequestTime maps to .Notification.SendEmail.DnsInfo.DomainVerificationRequestTime
	// - notification.sendEmail.dnsInfo.pendingCustomDomain maps to .Notification.SendEmail.DnsInfo.PendingCustomDomain
	// - notification.sendEmail.resetPasswordTemplate.customized maps to .Notification.SendEmail.ResetPasswordTemplate.Customized
	// - notification.sendEmail.revertSecondFactorAdditionTemplate.customized maps to .Notification.SendEmail.RevertSecondFactorAdditionTemplate.Customized
	// - notification.sendEmail.verifyEmailTemplate.customized maps to .Notification.SendEmail.VerifyEmailTemplate.Customized
	// - notification.sendSms.smsTemplate.content maps to .Notification.SendSms.SmsTemplate.Content
	// - observedGeneration: standard KCC observed generation (not an API field)
	// - signIn.hashConfig (algorithm, memoryCost, rounds, saltSeparator, signerKey) maps to .SignIn.HashConfig
	// - subtype maps to .Subtype

	// Spec fields
	f.SpecField(".AuthorizedDomains")
	f.SpecField(".BlockingFunctions")
	f.SpecField(".Client.Permissions")
	f.SpecField(".Mfa")
	f.SpecField(".Monitoring")
	f.SpecField(".MultiTenant")
	f.SpecField(".Notification.DefaultLocale")
	f.SpecField(".Notification.SendEmail.CallbackUri")
	f.SpecField(".Notification.SendEmail.ChangeEmailTemplate.Body")
	f.SpecField(".Notification.SendEmail.ChangeEmailTemplate.BodyFormat")
	f.SpecField(".Notification.SendEmail.ChangeEmailTemplate.ReplyTo")
	f.SpecField(".Notification.SendEmail.ChangeEmailTemplate.SenderDisplayName")
	f.SpecField(".Notification.SendEmail.ChangeEmailTemplate.SenderLocalPart")
	f.SpecField(".Notification.SendEmail.ChangeEmailTemplate.Subject")
	f.SpecField(".Notification.SendEmail.DnsInfo.UseCustomDomain")
	f.SpecField(".Notification.SendEmail.Method")
	f.SpecField(".Notification.SendEmail.ResetPasswordTemplate.Body")
	f.SpecField(".Notification.SendEmail.ResetPasswordTemplate.BodyFormat")
	f.SpecField(".Notification.SendEmail.ResetPasswordTemplate.ReplyTo")
	f.SpecField(".Notification.SendEmail.ResetPasswordTemplate.SenderDisplayName")
	f.SpecField(".Notification.SendEmail.ResetPasswordTemplate.SenderLocalPart")
	f.SpecField(".Notification.SendEmail.ResetPasswordTemplate.Subject")
	f.SpecField(".Notification.SendEmail.RevertSecondFactorAdditionTemplate.Body")
	f.SpecField(".Notification.SendEmail.RevertSecondFactorAdditionTemplate.BodyFormat")
	f.SpecField(".Notification.SendEmail.RevertSecondFactorAdditionTemplate.ReplyTo")
	f.SpecField(".Notification.SendEmail.RevertSecondFactorAdditionTemplate.SenderDisplayName")
	f.SpecField(".Notification.SendEmail.RevertSecondFactorAdditionTemplate.SenderLocalPart")
	f.SpecField(".Notification.SendEmail.RevertSecondFactorAdditionTemplate.Subject")
	f.SpecField(".Notification.SendEmail.Smtp")
	f.SpecField(".Notification.SendEmail.VerifyEmailTemplate.Body")
	f.SpecField(".Notification.SendEmail.VerifyEmailTemplate.BodyFormat")
	f.SpecField(".Notification.SendEmail.VerifyEmailTemplate.ReplyTo")
	f.SpecField(".Notification.SendEmail.VerifyEmailTemplate.SenderDisplayName")
	f.SpecField(".Notification.SendEmail.VerifyEmailTemplate.SenderLocalPart")
	f.SpecField(".Notification.SendEmail.VerifyEmailTemplate.Subject")
	f.SpecField(".Notification.SendSms.UseDeviceLocale")
	f.SpecField(".Quota")
	f.SpecField(".SignIn.AllowDuplicateEmails")
	f.SpecField(".SignIn.Anonymous")
	f.SpecField(".SignIn.Email")
	f.SpecField(".SignIn.PhoneNumber")

	// Status fields
	f.StatusField(".Client.ApiKey")
	f.StatusField(".Client.FirebaseSubdomain")
	f.StatusField(".Notification.SendEmail.ChangeEmailTemplate.Customized")
	f.StatusField(".Notification.SendEmail.DnsInfo.CustomDomain")
	f.StatusField(".Notification.SendEmail.DnsInfo.CustomDomainState")
	f.StatusField(".Notification.SendEmail.DnsInfo.DomainVerificationRequestTime")
	f.StatusField(".Notification.SendEmail.DnsInfo.PendingCustomDomain")
	f.StatusField(".Notification.SendEmail.ResetPasswordTemplate.Customized")
	f.StatusField(".Notification.SendEmail.RevertSecondFactorAdditionTemplate.Customized")
	f.StatusField(".Notification.SendEmail.VerifyEmailTemplate.Customized")
	f.StatusField(".Notification.SendSms.SmsTemplate")
	f.StatusField(".SignIn.HashConfig")
	f.StatusField(".Subtype")

	// Identity fields
	f.IdentityField(".Name")

	// JSON bookkeeping fields
	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ServerResponse")

	// Untriaged / unimplemented API fields
	f.Unimplemented_NotYetTriaged(".AutodeleteAnonymousUsers")
	f.Unimplemented_NotYetTriaged(".BlockingFunctions.ForwardInboundCredentials")
	f.Unimplemented_NotYetTriaged(".DefaultHostingSite")
	f.Unimplemented_NotYetTriaged(".EmailPrivacyConfig")
	f.Unimplemented_NotYetTriaged(".Mfa.EnabledProviders")
	f.Unimplemented_NotYetTriaged(".Mfa.ProviderConfigs")
	f.Unimplemented_NotYetTriaged(".MobileLinksConfig")
	f.Unimplemented_NotYetTriaged(".Notification.SendEmail.LegacyResetPasswordTemplate")
	f.Unimplemented_NotYetTriaged(".PasswordPolicyConfig")
	f.Unimplemented_NotYetTriaged(".RecaptchaConfig")
	f.Unimplemented_NotYetTriaged(".SmsRegionConfig")

	return f
}
