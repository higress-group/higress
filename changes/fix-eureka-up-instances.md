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

# Route only to UP instances of Eureka services

Instances in status `OUT_OF_SERVICE`, `DOWN`, `STARTING` or `UNKNOWN` were
published as normal endpoints and kept receiving traffic. They are now skipped,
as the official Eureka client does by default. If a service has no `UP` instance
left, the last known endpoints are kept, which is unchanged for a service whose
instance list becomes empty.
