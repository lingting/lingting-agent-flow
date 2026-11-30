// 本文件登记 tests/unit/apigen 的全部用例，按方向分组，便于按文件核对覆盖面。
//
// 用例只读仓库源码并调用 internal/apigen 的导出函数：它们验证的是"当前源码能被正确扫描、
// 校验并生成"，而不是一份脱离源码的模拟数据。
package apigen

var (
	// 扫描与 DSL：87 条路由全部扫到、标识唯一、路径常量可回溯、方法白名单成立。
	_ = register("scan-covers-every-route", runScanCoversEveryRoute)
	_ = register("scan-produces-unique-routes", runScanProducesUniqueRoutes)
	_ = register("scan-records-path-constants", runScanRecordsPathConstants)
	_ = register("scan-rejects-unknown-methods", runScanRejectsUnknownMethods)
	_ = register("inspect-reports-fields", runInspectReportsFields)
	_ = register("inspect-rejects-unknown-type", runInspectRejectsUnknownType)

	// 签名与参数：Path 占位符顺序、Query 字段来源、Body 与 OptionalBody 的区分。
	_ = register("signature-carries-path-params", runSignatureCarriesPathParams)
	_ = register("signature-carries-query-fields", runSignatureCarriesQueryFields)
	_ = register("signature-distinguishes-optional-body", runSignatureDistinguishesOptionalBody)
	_ = register("signature-rejects-bodyless-routes", runSignatureRejectsBodylessRoutes)
	_ = register("signature-carries-no-cookie-params", runSignatureCarriesNoCookieParams)

	// 响应语义：七种标记类型各自的状态、流式响应的帧载荷、204 无载荷。
	_ = register("response-statuses-match-markers", runResponseStatusesMatchMarkers)
	_ = register("response-stream-is-typed", runResponseStreamIsTyped)
	_ = register("response-payloads-are-typed", runResponsePayloadsAreTyped)

	// 类型映射：稳定排序、字段契约、omitempty 陷阱、可空语义、domain 内嵌。
	_ = register("types-are-stable-and-complete", runTypesAreStableAndComplete)
	_ = register("types-carry-field-contracts", runTypesCarryFieldContracts)
	_ = register("types-mark-omitempty-time-as-required", runTypesMarkOmittemptyTimeAsRequired)
	_ = register("types-mark-pointer-fields-nullable", runTypesMarkPointerFieldsNullable)
	_ = register("types-expand-domain-embedding", runTypesExpandDomainEmbedding)

	// 错误映射表：顺序、类型规则、错误码声明集合。
	_ = register("errors-preserve-declaration-order", runErrorsPreserveDeclarationOrder)
	_ = register("errors-place-specific-before-broad", runErrorsPlaceSpecificBeforeBroad)
	_ = register("errors-carry-type-rule", runErrorsCarryTypeRule)
	_ = register("errors-cover-declared-codes", runErrorsCoverDeclaredCodes)

	// 生成确定性：两次生成字节一致、清单完整、-check 与参数校验。
	_ = register("generate-is-deterministic", runGenerateIsDeterministic)
	_ = register("generate-produces-route-manifest", runGenerateProducesRouteManifest)
	_ = register("generate-check-accepts-current-tree", runGenerateCheckAcceptsCurrentTree)
	_ = register("generate-rejects-unknown-flag", runGenerateRejectsUnknownFlag)
)
