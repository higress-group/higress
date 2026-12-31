<!--
Copyright 2026 alibaba

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
-->

# Use the node address for Consul services registered without an address

The service address is optional in Consul, and the node address must be used
when it is empty. Higress published an endpoint with an empty address instead.
Envoy rejects the whole EDS response in that case, so services from other
registries in the same response lost their endpoints too and returned `503`.
The built-in `consul` service never has a service address, so a Consul registry
without `consulServiceTag` was enough to trigger this. The node address is now
used as the fallback, and services whose address is a domain name are resolved
by DNS, as is already done for Nacos.
