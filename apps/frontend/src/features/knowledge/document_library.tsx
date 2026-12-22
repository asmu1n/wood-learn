import { Button, Text, View } from '@tarojs/components';
import Taro from '@tarojs/taro';
import { useCallback, useRef, useState } from 'react';

import { cn } from '@/lib/cn';
import { usePolling } from '@/hooks/use_polling';

import { deleteDocument, listDocuments, retryDocumentIndex, uploadDocument, type Document } from './api';
import { chooseDocument, validateDocument } from './file_picker';

export interface SelectedDocument {
    id: string;
    name: string;
    userId: string;
}

type Operation = { kind: 'upload' } | { kind: 'remove' | 'retry'; id: string };

function fileSize(bytes: number) {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MiB`;
}

export function DocumentLibrary({ onChoose }: { onChoose?: (document: SelectedDocument) => void }) {
    const [page, setPage] = useState(1);
    return <DocumentPage key={page} page={page} goToPage={setPage} onChoose={onChoose} />;
}

function DocumentPage({
    page,
    goToPage,
    onChoose
}: {
    page: number;
    goToPage: (page: number) => void;
    onChoose?: (document: SelectedDocument) => void;
}) {
    const load = useCallback(async () => {
        const result = await listDocuments(page);
        const pending = result.items.some(({ status, retryExhausted }) => status === 'pending' && !retryExhausted);
        return { ...result, status: pending ? 'running' : 'completed' };
    }, [page]);
    const { value, error, retry } = usePolling(load);
    const [actionError, setActionError] = useState<{ id?: string; message: string }>();
    const [operation, setOperation] = useState<Operation>();
    const busy = !!operation;
    const action = useRef(false);

    async function run(current: Operation, task: () => Promise<void>) {
        if (action.current) {
            return;
        }
        action.current = true;
        setOperation(current);
        setActionError(undefined);
        try {
            await task();
        } catch (cause) {
            setActionError({
                id: current.kind === 'upload' ? undefined : current.id,
                message: cause instanceof Error ? cause.message : '操作失败，请重试'
            });
        } finally {
            action.current = false;
            setOperation(undefined);
        }
    }

    async function add() {
        await run({ kind: 'upload' }, async () => {
            const file = await chooseDocument();
            if (!file) {
                return;
            }
            try {
                validateDocument(file);
                await uploadDocument(file.path, file.name, value?.userId);
                if (page === 1) {
                    retry();
                } else {
                    goToPage(1);
                }
            } finally {
                file.release?.();
            }
        });
    }

    async function remove(doc: Document, userId: string) {
        await run({ kind: 'remove', id: doc.documentId }, async () => {
            const { confirm } = await Taro.showModal({
                title: '删除文档',
                content: `确定删除「${doc.fileName}」？删除后无法恢复。`,
                confirmText: '删除',
                confirmColor: '#161510',
                cancelColor: '#161510'
            });
            if (!confirm) {
                return;
            }
            await deleteDocument(doc.documentId, userId);
            if (page > 1 && value?.items.length === 1) {
                goToPage(page - 1);
            } else {
                retry();
            }
        });
    }

    function reindex(doc: Document, userId: string) {
        return run({ kind: 'retry', id: doc.documentId }, async () => {
            await retryDocumentIndex(doc.documentId, userId);
            retry();
        });
    }

    function changePage(next: number) {
        goToPage(next);
        if (!onChoose) void Taro.pageScrollTo({ scrollTop: 0, duration: 0 });
    }

    const listError = actionError && !actionError.id ? actionError.message : error;
    const hasNext = !!value && value.items.length === value.pageSize;
    return (
        <View
            className={
                onChoose
                    ? 'mb-4 rule-t wrap-anywhere text-sleeve-ink'
                    : 'mt-6 grid grid-cols-1 gap-6 wrap-anywhere text-sleeve-ink wide:mt-12 wide:grid-cols-[minmax(18rem,2fr)_minmax(0,3fr)] wide:gap-12'
            }
        >
            {!onChoose ? (
                <View>
                    <View className="flex flex-row-reverse items-center justify-between gap-4 wide:flex-col wide:items-start wide:gap-6">
                        <View className="knowledge-art aspect-480/304 w-[38%] max-w-48 shrink-0 wide:w-full wide:max-w-104" aria-hidden />
                        <View>
                            <Text className="block text-2xl leading-[var(--leading-heading)] font-black">我的知识库</Text>
                            <Text className="mt-2 block text-sm wide:text-base">索引就绪后，可在闯关首页选择文档出题。</Text>
                        </View>
                    </View>
                    <Button
                        className="sleeve-button mt-4 sleeve-action justify-between rule-strong px-4 wide:mt-6"
                        disabled={busy || undefined}
                        onClick={() => void add()}
                    >
                        <Text>{operation?.kind === 'upload' ? '正在处理文档…' : '上传文档'}</Text>
                        <Text aria-hidden>＋</Text>
                    </Button>
                    <Text className="mt-2 block text-xs wide:text-sm">
                        支持 TXT、Markdown 和 DOCX，单个文件最大 10 MiB，解析后文本不超过 512 KiB。
                    </Text>
                </View>
            ) : null}
            <View>
                <View className="flex flex-wrap items-center justify-between gap-2 rule-b-strong pb-2">
                    <Text className={cn('text-xl font-black', onChoose ? 'text-sm' : 'wide:text-2xl')}>
                        {onChoose ? '选择已就绪的文档' : '文档目录'}
                    </Text>
                    <Button
                        className="sleeve-button px-1 underline hover:bg-spot"
                        disabled={busy || undefined}
                        onClick={() => {
                            setActionError(undefined);
                            retry();
                        }}
                    >
                        {error ? '重试查询' : '刷新文档'}
                    </Button>
                </View>
                {listError ? (
                    <Text className="my-4 block text-sm" aria-live="polite">
                        ! {listError}
                    </Text>
                ) : null}
                {value?.items.length ? (
                    value.items.map((doc, index) => {
                        const ready = doc.status === 'ready' && !doc.retryExhausted;
                        const retrying = operation?.kind === 'retry' && operation.id === doc.documentId;
                        const removing = operation?.kind === 'remove' && operation.id === doc.documentId;
                        return (
                            <View
                                className={cn(
                                    'grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-3 rule-b py-4',
                                    onChoose ? 'gap-2' : 'wide:gap-4 wide:py-6'
                                )}
                                key={doc.documentId}
                            >
                                <Text className="pt-1 font-mono text-sm font-bold">
                                    {String((page - 1) * value.pageSize + index + 1).padStart(2, '0')}
                                </Text>
                                <View>
                                    <Text
                                        className={cn('block text-base font-bold break-normal wrap-anywhere', onChoose ? 'text-sm' : 'wide:text-xl')}
                                    >
                                        {doc.fileName}
                                    </Text>
                                    <View
                                        className={cn(
                                            'my-1 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-xs leading-[var(--leading-label)] font-bold',
                                            !onChoose && 'wide:text-sm'
                                        )}
                                    >
                                        <Text>{doc.fileType.toUpperCase()}</Text>
                                        <Text>{fileSize(doc.size)}</Text>
                                        <Text>{doc.chunkCount} 个片段</Text>
                                    </View>
                                    <Text className="block text-sm font-bold">
                                        {doc.retryExhausted ? '× 索引失败' : ready ? '✓ 可用于出题' : '… 正在建立索引'}
                                    </Text>
                                    {actionError?.id === doc.documentId ? (
                                        <Text className="mt-1 block text-sm" aria-live="polite">
                                            ! {actionError.message}
                                        </Text>
                                    ) : doc.error ? (
                                        <Text className="mt-1 block text-sm">{doc.error}</Text>
                                    ) : null}
                                </View>
                                <View className={cn('flex flex-col flex-wrap items-center gap-1 self-center', !onChoose && 'wide:flex-row')}>
                                    {doc.retryExhausted ? (
                                        <Button
                                            className="sleeve-button rule-strong bg-sleeve-ink text-sleeve-paper"
                                            aria-label={`重试索引：${doc.fileName}`}
                                            disabled={busy || undefined}
                                            onClick={() => void reindex(doc, value.userId)}
                                        >
                                            {retrying ? '重试中…' : '重试索引'}
                                        </Button>
                                    ) : null}
                                    {onChoose ? (
                                        <Button
                                            className="sleeve-button rule-strong bg-spot text-contrast"
                                            aria-label={`选择${doc.fileName}`}
                                            disabled={busy || !ready || undefined}
                                            onClick={() => onChoose({ id: doc.documentId, name: doc.fileName, userId: value.userId })}
                                        >
                                            选择
                                        </Button>
                                    ) : (
                                        <Button
                                            className="sleeve-button underline hover:bg-spot"
                                            aria-label={`删除${doc.fileName}`}
                                            disabled={busy || undefined}
                                            onClick={() => void remove(doc, value.userId)}
                                        >
                                            {removing ? '处理中…' : '删除'}
                                        </Button>
                                    )}
                                </View>
                            </View>
                        );
                    })
                ) : value || !error ? (
                    <Text className="my-4 block text-sm" aria-live="polite">
                        {!value
                            ? '正在加载文档…'
                            : page > 1
                              ? '本页没有文档'
                              : onChoose
                                ? '暂无文档，请前往「管理知识库」上传。'
                                : '暂无文档，上传第一份学习资料吧。'}
                    </Text>
                ) : null}
                {page > 1 || hasNext ? (
                    <View className="flex flex-wrap items-center justify-between gap-2 pt-4 pb-2">
                        <Button className="sleeve-button rule-strong" disabled={busy || page === 1 || undefined} onClick={() => changePage(page - 1)}>
                            ← 上一页
                        </Button>
                        <Text className="font-mono text-xs leading-[var(--leading-label)] font-bold">第 {page} 页</Text>
                        <Button className="sleeve-button rule-strong" disabled={busy || !hasNext || undefined} onClick={() => changePage(page + 1)}>
                            下一页 →
                        </Button>
                    </View>
                ) : null}
                {value?.items.length ? (
                    <Text className="mt-3 block text-right font-mono text-xs leading-[var(--leading-label)] font-bold">
                        本页 {value.items.length} 份文档
                    </Text>
                ) : null}
            </View>
        </View>
    );
}
