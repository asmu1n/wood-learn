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
            <View className="flex flex-col items-center gap-2 px-3 pt-3 pb-5">
                <Avatar avatarUrl={profile.avatarUrl} nickname={profile.nickname} />
                <Text className="max-w-full text-xl font-extrabold break-words">{profile.nickname || '已登录'}</Text>
                {editing ? null : (
                    <Button className="study-button study-button-secondary study-button-small" onClick={edit}>
                        编辑资料
                    </Button>
                )}
            </View>
            <View className="study-panel mb-3 grid grid-cols-3 px-2 py-4 text-center">
                <View>
                    <Text className="block text-xl font-extrabold text-accent-ink">{profile.submissionCount}</Text>
                    <Text className="block text-xs text-muted" aria-label={`${profile.submissionCount} 次闯关`}>
                        闯关次数
                    </Text>
                </View>
                <View className="border-l border-solid border-line">
                    <Text className="block text-xl font-extrabold text-accent-ink">
                        {profile.correctCount} / {profile.questionCount}
                    </Text>
                    <Text className="block text-xs text-muted">答对题数</Text>
                </View>
                <View className="border-l border-solid border-line">
                    <Text className="block text-xl font-extrabold text-accent-ink">{profile.averageAccuracy}%</Text>
                    <Text className="block text-xs text-muted">平均正确率</Text>
                </View>
            </View>
            <View className="study-panel mb-3 flex items-center justify-between gap-3">
                <Text className="font-bold">经验值</Text>
                <Text className="rounded-full bg-accent-gradient px-3 py-1 text-sm font-extrabold text-white">{profile.totalXp} XP ⭐</Text>
            </View>
            {editing ? (
                <View className="study-panel mb-3">
                    <Text className="block text-sm font-bold">昵称</Text>
                    <Input
                        className="study-field mt-1 min-h-11"
                        value={nickname}
                        placeholder="输入昵称"
                        maxlength={200}
                        disabled={saving}
                        onInput={(event) => setNickname(event.detail.value)}
                    />
                    <Text className="mt-3 block text-sm font-bold">头像 URL</Text>
                    <Input
                        className="study-field mt-1 min-h-11"
                        value={avatarUrl}
                        placeholder="https://"
                        maxlength={500}
                        disabled={saving}
                        onInput={(event) => setAvatarUrl(event.detail.value)}
                    />
                    {error ? <Text className="mt-3 block text-sm text-danger">{error}</Text> : null}
                    <View className="mt-3 grid grid-cols-2 gap-2">
                        <Button className="study-button study-button-muted w-full" disabled={saving || undefined} onClick={() => setEditing(false)}>
                            取消
                        </Button>
                        <Button
                            className="study-button study-button-primary w-full"
                            disabled={saving || !hasChanges || undefined}
                            onClick={() => void save()}
                        >
                            {saving ? '保存中' : '保存资料'}
                        </Button>
                    </View>
                </View>
            ) : null}
        </>
    );
}
