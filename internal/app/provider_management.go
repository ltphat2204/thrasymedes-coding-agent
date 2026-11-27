package app

import "thrasymedes/internal/usecase/provider"

const ChatGPTUsageURL = provider.ChatGPTUsageURL

// Management contracts are owned by their use-case consumer. The executable
// supplies adapters; this compatibility boundary does not construct defaults.
type Browser = provider.Browser
type ChatGPTLoginOptions = provider.ChatGPTLoginOptions
type ChatGPTLogout = provider.ChatGPTLogout
type ListedModel = provider.ListedModel
type ProviderManagement = provider.Management
