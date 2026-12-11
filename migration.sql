CREATE TABLE IF NOT EXISTS organizations (
    id VARBINARY(255) PRIMARY KEY,
    owner_type VARBINARY(255) NOT NULL,
    owner_id VARBINARY(255) NOT NULL,
    name TEXT NOT NULL,
    INDEX organizations_by_owner (owner_type,owner_id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS organization_members (
    organization_id VARBINARY(255) NOT NULL,
    FOREIGN KEY (organization_id) REFERENCES organizations(id),
    user_id VARBINARY(255) NOT NULL,
    role VARCHAR(16) NOT NULL CHECK (role IN ('owner','member')),
    PRIMARY KEY (organization_id,user_id)
) ENGINE=InnoDB;
