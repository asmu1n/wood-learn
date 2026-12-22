import { Button, Input, Text, View } from '@tarojs/components';
import { useRef, useState } from 'react';

import { Avatar } from '@/components/avatar';

import { type Profile, type ProfilePatch, updateProfile } from './api';

export function ProfileCard({ profile, onSaved }: { profile: Profile; onSaved: (profile: Profile) => void }) {
    const [editing, setEditing] = useState(false);
    const [nickname, setNickname] = useState('');
    const [avatarUrl, setAvatarUrl] = useState('');
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const submitting = useRef(false);
    const patch: ProfilePatch = {};
    if (nickname.trim() !== profile.nickname) {
        patch.nickname = nickname.trim();
    }
    if (avatarUrl.trim() !== profile.avatarUrl) {
        patch.avatarUrl = avatarUrl.trim();
    }
    const hasChanges = Object.keys(patch).length > 0;

    function edit() {
        setNickname(profile.nickname);
        setAvatarUrl(profile.avatarUrl);
        setError('');
        setEditing(true);
    }

    async function save() {
        if (submitting.current || !hasChanges) {
            return;
        }

        if (patch.nickname && Array.from(patch.nickname).length > 100) {
            setError('昵称最多 100 个字符');
            return;
        }
        if (patch.avatarUrl && !/^https?:\/\/[^/?#\s]+/i.test(patch.avatarUrl)) {
            setError('请输入以 http:// 或 https:// 开头的头像链接');
            return;
        }

        submitting.current = true;
        setSaving(true);
        setError('');
        try {
            onSaved(await updateProfile(profile.id, patch));
            setEditing(false);
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : '资料保存失败，请重试');
        } finally {
            submitting.current = false;
            setSaving(false);
        }
    }

    return (
        <>
            <View className="flex flex-nowrap items-center justify-start gap-4">
                <View className="m-1 flex h-22 w-22 shrink-0 items-center justify-center rounded-full bg-sleeve-ink disc-rim wide:h-30 wide:w-30">
                    <Avatar avatarUrl={profile.avatarUrl} nickname={profile.nickname || 'W'} />
                </View>
                <View className="min-w-0 flex-1">
                    <Text className="block text-2xl leading-[var(--leading-heading)] font-black">{profile.nickname || '已登录'}</Text>
                    {!editing ? (
                        <Button className="sleeve-button w-fit p-0 underline hover:bg-spot" onClick={edit}>
                            编辑资料
                        </Button>
                    ) : null}
                </View>
            </View>
            {editing ? (
                <View className="mt-4 rule-y py-4 text-sm font-bold">
                    <View className="flex flex-wrap items-center justify-between gap-2">
                        <Text>昵称</Text>
                        <Text className="sleeve-caption">{Array.from(nickname.trim()).length} / 100</Text>
                    </View>
                    <Input
                        className="sleeve-field mx-0 mt-2 mb-3 box-border block h-11 w-full rounded-none rule-strong px-3 text-base font-normal"
                        aria-label="昵称"
                        value={nickname}
                        placeholder="输入昵称"
                        maxlength={200}
                        disabled={saving}
                        onInput={(event) => setNickname(event.detail.value)}
                    />
                    <Text>头像链接</Text>
                    <Input
                        className="sleeve-field mx-0 mt-2 mb-3 box-border block h-11 w-full rounded-none rule-strong px-3 text-base font-normal"
                        aria-label="头像链接"
                        value={avatarUrl}
                        placeholder="https://"
                        maxlength={500}
                        disabled={saving}
                        onInput={(event) => setAvatarUrl(event.detail.value)}
                    />
                    <Text className="text-xs font-normal">清空链接并保存可恢复默认头像。</Text>
                    {error ? (
                        <Text className="my-4 block text-sm" aria-live="polite">
                            ! {error}
                        </Text>
                    ) : null}
                    <View className="mt-4 grid grid-cols-2 gap-2">
                        <Button className="sleeve-button w-full rule-strong" disabled={saving || undefined} onClick={() => setEditing(false)}>
                            取消
                        </Button>
                        <Button
                            className="sleeve-button w-full rule-strong bg-sleeve-ink text-sleeve-paper"
                            disabled={saving || !hasChanges || undefined}
                            onClick={() => void save()}
                        >
                            {saving ? '保存中…' : '保存资料'}
                        </Button>
                    </View>
                </View>
            ) : null}
            <View className="my-4 wide:my-6">
                <Text className="sleeve-caption">累计经验</Text>
                <View className="mx-0 mt-1 mb-4 flex flex-wrap items-baseline justify-start gap-2 font-sans text-6xl leading-[var(--leading-display)] font-black tracking-[var(--tracking-display)] poster:text-8xl">
                    <Text>{profile.totalXp}</Text>
                    <Text className="bg-spot px-2 font-mono text-base font-bold tracking-[var(--tracking-label)] text-contrast">XP</Text>
                </View>
                <View className="grid grid-cols-[1fr_1.4fr_1fr] gap-1 rule-y py-3 text-center text-xs">
                    <View>
                        <Text className="block font-mono text-xl leading-[var(--leading-subheading)] font-bold narrow:text-base">
                            {profile.submissionCount}
                        </Text>
                        <Text>闯关次数</Text>
                    </View>
                    <View className="rule-l">
                        <Text className="block font-mono text-xl leading-[var(--leading-subheading)] font-bold narrow:text-base">
                            {profile.correctCount} / {profile.questionCount}
                        </Text>
                        <Text>答对题数</Text>
                    </View>
                    <View className="rule-l">
                        <Text className="block font-mono text-xl leading-[var(--leading-subheading)] font-bold narrow:text-base">
                            {profile.averageAccuracy}%
                        </Text>
                        <Text>平均正确率</Text>
                    </View>
                </View>
            </View>
        </>
    );
}
