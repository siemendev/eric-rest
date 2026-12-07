---
status: removed
area: operations
---
# `eric_rest_eric_process_results_total` is now `eric_rest_data_set_results_total`

The metric that counts ERiC's return codes for data sets was named after `/process`. With `/process` gone it is
named after the `/data-sets` routes it counts. The `code` label and its values stay the same.

**Before**

    eric_rest_eric_process_results_total{code="0"} 12

**After**

    eric_rest_data_set_results_total{code="0"} 12

**What to do:** rename the metric in dashboards, alerts and recording rules. The old name already counted the
`/data-sets` routes on 1.x, so the numbers continue where they were.
