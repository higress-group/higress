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

# Keep canary weights of one path from changing the other paths

All paths of an Ingress shared the destination objects of its
`higress.io/destination` annotation. When a canary Ingress covered only some of
the paths, normalizing the weights of the other paths overwrote the base weight of
the canary path, so the canary got a smaller share of the traffic than configured.
Each path now gets its own copy of the destinations.
