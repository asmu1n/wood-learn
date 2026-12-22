import assert from 'node:assert/strict';
import { test } from 'node:test';

import { ApiError, assertHTTPResponse, readAPIResponse, readHealthResponse } from '../src/lib/api/response.ts';

test('reads JSON requests and multipart responses across successful HTTP statuses', () => {
    assert.deepEqual(readAPIResponse({ statusCode: 202, data: '{"code":0,"data":{"id":"document"},"message":"ok"}' }), { id: 'document' });
    assert.equal(readAPIResponse({ statusCode: 200, data: { code: 0, data: null, message: 'ok' } }), null);
});

test('keeps the HTTP status, server code, message and request ID', () => {
    assert.throws(
        () =>
            readAPIResponse({
                statusCode: 409,
                header: { 'X-REQUEST-ID': 'fixture-request' },
                data: { code: 40900, data: null, message: '文档尚未就绪' }
            }),
        (error) =>
            error instanceof ApiError &&
            error.kind === 'http' &&
            error.status === 409 &&
            error.code === 40900 &&
            error.requestId === 'fixture-request' &&
            error.message === '文档尚未就绪'
    );
});

test('handles business failures, invalid responses and binary download errors distinctly', () => {
    assert.throws(() => readAPIResponse({ statusCode: 200, data: { code: 40000, data: null, message: '出错了' } }), { kind: 'business' });
    assert.throws(() => readAPIResponse({ statusCode: 200, data: '<html></html>' }), { kind: 'protocol' });
    assert.throws(() => assertHTTPResponse({ statusCode: 401 }), { kind: 'http', status: 401 });
});

test('health uses its own shape and hands failed async task results to feature code', () => {
    assert.doesNotThrow(() => readHealthResponse({ statusCode: 200, data: { status: 'ok' } }));
    assert.throws(() => readHealthResponse({ statusCode: 200, data: { status: 'unknown' } }), { kind: 'protocol' });
    const task = { status: 'failed', error: '复盘生成失败' };
    assert.deepEqual(readAPIResponse({ statusCode: 200, data: { code: 0, data: task, message: 'ok' } }), task);
});
