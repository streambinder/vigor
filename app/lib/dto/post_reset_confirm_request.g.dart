// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_reset_confirm_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostResetConfirmRequest _$PostResetConfirmRequestFromJson(
  Map<String, dynamic> json,
) => PostResetConfirmRequest(
  token: json['token'] as String? ?? '',
  password: json['password'] as String? ?? '',
);

Map<String, dynamic> _$PostResetConfirmRequestToJson(
  PostResetConfirmRequest instance,
) => <String, dynamic>{'token': instance.token, 'password': instance.password};
