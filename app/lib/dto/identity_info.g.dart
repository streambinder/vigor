// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'identity_info.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

IdentityInfo _$IdentityInfoFromJson(Map<String, dynamic> json) => IdentityInfo(
  provider: json['provider'] as String? ?? '',
  verified: json['verified'] as bool,
  createdAt: DateTime.parse(json['created_at'] as String),
);

Map<String, dynamic> _$IdentityInfoToJson(IdentityInfo instance) =>
    <String, dynamic>{
      'provider': instance.provider,
      'verified': instance.verified,
      'created_at': IdentityInfo._dateTimeToJson(instance.createdAt),
    };
