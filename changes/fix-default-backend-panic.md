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

# Do not crash on a default backend without a usable destination

An Ingress whose `spec.defaultBackend` is a resource backend crashed the
controller when its `higress.io/destination` annotation was missing, or when the
destination had no port. A resource of another kind had the same effect. The
controller crashed again after each restart as long as the Ingress existed, and a
gateway that was restarted in this state did not come up. Such a default backend
is now ignored with a warning, and a destination without a port is accepted, as
it already is for the paths of an Ingress.
