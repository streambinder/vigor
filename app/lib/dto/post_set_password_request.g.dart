// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_set_password_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostSetPasswordRequest _$PostSetPasswordRequestFromJson(
  Map<String, dynamic> json,
) => PostSetPasswordRequest(
  currentPassword: json['current_password'] as String? ?? '',
  newPassword: json['new_password'] as String? ?? '',
  refreshToken: json['refresh_token'] as String? ?? '',
);

Map<String, dynamic> _$PostSetPasswordRequestToJson(
  PostSetPasswordRequest instance,
) => <String, dynamic>{
  'current_password': instance.currentPassword,
  'new_password': instance.newPassword,
  'refresh_token': instance.refreshToken,
};
