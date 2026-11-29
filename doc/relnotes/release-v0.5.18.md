# Release Notes v0.5.18

This patch fixes four security vulnerabilities, which overlap.

Reader didn't handle the DictCap correctly. It has now a default limit
of 128 MB, which should cover most xz files available in the wild. A
higher DictCap can be set by the consumers.

The buffer doesn't allocate dictionary size at the beginning, but
increases the buffer if needed. 

The reader had also the problem that it didn't implement LC+LP <= 4 for
the properties provided by the chunk headers, which could lead to
additional allocations.

The writer could create defect compression files if specific parameters
would have been set. This behavior has been fixed.

Here are the Github security advisories describing the issues. I will
request CVEs for all of them, after this release has been published.

* GHSA-8p7f-9p54-8m3f
* GHSA-h7m2-rg5c-3fxm
* GHSA-gjv9-vwrp-2v82 
* GHSA-rrhf-9jxj-634p
